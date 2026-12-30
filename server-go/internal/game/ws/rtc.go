package ws

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"

	"kartsim/internal/shared/apierr"
)

// WebRTC transport (POST /multiplayer/offer). The browser offers two
// negotiated data channels and the node answers with all its ICE
// candidates at once (no trickle):
//
//   - "control" (id 0, ordered and reliable) carries the JSON commands and
//     events of the WebSocket text frames;
//   - "motion" (id 1, unordered, no retransmits) carries the binary motion
//     frames, so a lost or late frame never holds back the newer ones (a
//     WebSocket delivers them in order over TCP).
//
// Both run through the same connection code as a WebSocket: rate limits,
// hello, the lobby and the outbound queue. A browser that cannot reach the
// node over UDP falls back to the WebSocket.

// RTCOptions configure the WebRTC transport (KART_WEBRTC_*).
type RTCOptions struct {
	// UDPPort, when set, carries every peer's traffic on this one UDP port
	// (an ICE UDP mux), which is what a firewall or a container publishes.
	// Zero uses a random port per peer.
	UDPPort int
	// PublicIPs replace the host candidates' addresses (1:1 NAT: a cloud VM
	// or a container whose public address is not on an interface).
	PublicIPs []string
	// IncludeLoopback offers 127.0.0.1 candidates too (a browser on the same
	// machine as the node, local development).
	IncludeLoopback bool
}

const (
	// maxOfferBytes bounds the signaling request; maxSDPBytes the SDP in it
	// (the browser's answer check uses the same 32 KiB).
	maxOfferBytes = 64 << 10
	maxSDPBytes   = 32 << 10
	// gatherTimeout bounds waiting for the node's own ICE candidates.
	gatherTimeout = 5 * time.Second
	// openTimeout closes a peer whose control channel never opened.
	openTimeout = 20 * time.Second
	// racingGrace is how long a racer whose path is lost keeps its place; the
	// browser drives on alone meanwhile and keeps restarting ICE (session,
	// below). It outlasts the browser's own wait (DISCONNECT_GRACE_MS, 5 min;
	// upstream 3 s and 10 s). Outside a race idleGrace applies, so a closed
	// browser does not hold a seat for long.
	racingGrace = 5*time.Minute + 10*time.Second
	idleGrace   = 90 * time.Second
	// rtcInbox is how many received messages may wait for the reader.
	rtcInbox = 512
	// motionBuffered drops motion frames while this much is still unsent:
	// a newer frame supersedes them anyway.
	motionBuffered = 64 << 10
)

var errRTCSendBuffer = errors.New("WebRTC send buffer overflow")

// EnableWebRTC starts serving OfferHandler with these options; until then
// (and after a failure) the node offers only the WebSocket.
func (s *Server) EnableWebRTC(opts RTCOptions) error {
	var engine webrtc.SettingEngine
	engine.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeUDP4, webrtc.NetworkTypeUDP6})
	engine.SetIncludeLoopbackCandidate(opts.IncludeLoopback)
	// Browsers hide their host addresses behind mDNS names.
	engine.SetICEMulticastDNSMode(ice.MulticastDNSModeQueryOnly)
	engine.SetICETimeouts(5*time.Second, racingGrace, 2*time.Second)
	// Commands lost in an outage are sent again soon after it, not up to a
	// minute later.
	engine.SetSCTPRTOMax(3 * time.Second)
	if len(opts.PublicIPs) > 0 {
		for _, ip := range opts.PublicIPs {
			if net.ParseIP(ip) == nil {
				return fmt.Errorf("KART_WEBRTC_PUBLIC_IPS: %q is not an IP address", ip)
			}
		}
		if err := engine.SetICEAddressRewriteRules(webrtc.ICEAddressRewriteRule{
			External: opts.PublicIPs, AsCandidateType: webrtc.ICECandidateTypeHost,
		}); err != nil {
			return err
		}
	}
	var mux io.Closer
	if opts.UDPPort > 0 {
		muxOpts := []ice.UDPMuxFromPortOption{}
		if opts.IncludeLoopback {
			muxOpts = append(muxOpts, ice.UDPMuxFromPortWithLoopback())
		}
		udp, err := ice.NewMultiUDPMuxFromPort(opts.UDPPort, muxOpts...)
		if err != nil {
			return fmt.Errorf("WebRTC UDP port %d: %w", opts.UDPPort, err)
		}
		engine.SetICEUDPMux(udp)
		mux = udp
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rtc = webrtc.NewAPI(webrtc.WithSettingEngine(engine))
	s.rtcMux = mux
	return nil
}

// WebRTCEnabled reports whether OfferHandler answers offers.
func (s *Server) WebRTCEnabled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rtc != nil
}

// OfferHandler answers a browser's WebRTC offer and runs the connection on
// its data channels. Without EnableWebRTC it answers 501 USE_WEBSOCKET,
// which the browser takes as "use the WebSocket".
func (s *Server) OfferHandler() http.Handler {
	return http.HandlerFunc(s.serveOffer)
}

func (s *Server) serveOffer(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin != "" && !s.originAllowed(r) {
		apierr.WriteError(w, apierr.New(http.StatusForbidden, "ORIGIN_NOT_ALLOWED"))
		return
	}
	var request struct {
		Type string `json:"type"`
		SDP  string `json:"sdp"`
		// Session (not upstream) restarts ICE on the live connection that got
		// this secret with its first answer.
		Session string `json:"session"`
	}
	body := http.MaxBytesReader(w, r.Body, maxOfferBytes)
	if err := json.NewDecoder(body).Decode(&request); err != nil || request.Type != "offer" ||
		request.SDP == "" || len(request.SDP) > maxSDPBytes {
		apierr.WriteError(w, apierr.New(http.StatusBadRequest, "INVALID_OFFER"))
		return
	}

	if request.Session != "" {
		s.resume(w, request.Session, request.SDP)
		return
	}

	busy := s.opts.Busy != nil && s.opts.Busy()
	s.mu.Lock()
	api := s.rtc
	var rejected *apierr.Error
	switch {
	case api == nil:
		rejected = apierr.New(http.StatusNotImplemented, "USE_WEBSOCKET")
	case s.closing:
		rejected = apierr.New(http.StatusServiceUnavailable, "SERVER_SHUTTING_DOWN")
	case s.opts.MaxConnections > 0 && len(s.conns)+s.upgrading >= s.opts.MaxConnections:
		rejected = apierr.New(http.StatusServiceUnavailable, "SERVER_FULL")
	case busy:
		rejected = apierr.New(http.StatusServiceUnavailable, "SERVER_BUSY")
	}
	if rejected != nil {
		s.mu.Unlock()
		apierr.WriteError(w, rejected)
		return
	}
	s.upgrading++
	s.mu.Unlock()
	registered := false
	defer func() {
		if !registered {
			s.mu.Lock()
			s.upgrading--
			s.mu.Unlock()
		}
	}()

	peer, err := newRTCPeer(api, s.opts)
	if err != nil {
		s.log.Warn("WebRTC peer not created", "error", err)
		apierr.WriteError(w, apierr.New(http.StatusInternalServerError, "INTERNAL_ERROR"))
		return
	}
	answer, err := peer.answer(request.SDP)
	if err != nil {
		_ = peer.pc.Close()
		s.log.Debug("WebRTC offer refused", "error", err)
		apierr.WriteError(w, apierr.New(http.StatusBadRequest, "INVALID_OFFER"))
		return
	}

	c := newConn(peer, s.opts, s.log, r)
	s.mu.Lock()
	s.upgrading--
	registered = true
	if s.closing {
		s.mu.Unlock()
		_ = peer.pc.Close()
		apierr.WriteError(w, apierr.New(http.StatusServiceUnavailable, "SERVER_SHUTTING_DOWN"))
		return
	}
	s.conns[c] = struct{}{}
	if s.sessions == nil {
		s.sessions = map[string]*rtcPeer{}
	}
	s.sessions[peer.session] = peer
	s.wg.Add(1)
	s.mu.Unlock()
	go s.runRTC(c, peer)
	writeAnswer(w, answer, peer.session)
}

func writeAnswer(w http.ResponseWriter, sdp, session string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]string{"type": "answer", "sdp": sdp, "session": session})
}

// resume answers an ICE restart: the browser lost its path (or changed
// network) and offers new candidates for the same connection. DTLS and SCTP
// go on, so the data channels stay open and lost commands are sent again.
// 410 tells the browser that the connection is gone for good.
func (s *Server) resume(w http.ResponseWriter, session, sdp string) {
	s.mu.Lock()
	peer := s.sessions[session]
	s.mu.Unlock()
	if peer == nil || peer.hasEnded() {
		s.log.Info("race connection resume refused", "reason", "session gone")
		apierr.WriteError(w, apierr.New(http.StatusGone, "SESSION_GONE"))
		return
	}
	lost := peer.lostFor(time.Now())
	answer, err := peer.answer(sdp)
	if err != nil {
		s.log.Warn("race connection resume failed", "error", err)
		apierr.WriteError(w, apierr.New(http.StatusBadRequest, "INVALID_OFFER"))
		return
	}
	s.log.Info("race connection resuming", "lostMs", lost.Milliseconds())
	writeAnswer(w, answer, session)
}

// originAllowed is the WebSocket upgrader's origin policy.
func (s *Server) originAllowed(r *http.Request) bool {
	return s.upgrader.CheckOrigin == nil || s.upgrader.CheckOrigin(r)
}

// runRTC is the connection's reader: it runs the received messages in order
// on one goroutine (like a WebSocket's read loop) until the peer goes away,
// then releases the player.
func (s *Server) runRTC(c *conn, peer *rtcPeer) {
	defer s.wg.Done()
	if s.opts.HelloTimeout > 0 {
		timer := time.AfterFunc(s.opts.HelloTimeout+openTimeout, func() {
			if !s.lobby.Admitted(c.client) {
				c.closeWith(websocket.ClosePolicyViolation, "hello timeout")
			}
		})
		defer timer.Stop()
	}
	go c.writeLoop()
	idle := time.NewTicker(time.Second)
	defer idle.Stop()
	opened := time.Now()
	last := time.Now()
	reason := ""
	var outage time.Duration // how long the path has been lost
loop:
	for {
		select {
		case <-c.done:
			reason = "closed by the node"
			break loop
		case <-peer.ended:
			break loop
		case message := <-peer.inbox:
			last = time.Now()
			if len(message.data) > int(s.opts.ReadLimit) {
				reason = "message too big"
				c.closeWith(websocket.CloseMessageTooBig, "message too big")
				break loop
			}
			if !s.receive(c, message.kind, message.data) {
				reason = "message refused"
				break loop
			}
		case now := <-idle.C:
			lost := peer.lostFor(now)
			switch {
			case lost > 0 && outage == 0:
				name, phase := s.lobby.Describe(c.client)
				s.log.Info("race connection path lost", "player", name, "phase", phase)
			case lost == 0 && outage > 0:
				name, phase := s.lobby.Describe(c.client)
				s.log.Info("race connection path recovered", "player", name, "phase", phase,
					"lostMs", outage.Milliseconds())
			}
			outage = lost
			if lost > 0 {
				last = now // silence is expected; the grace decides
				// Its missing motion looks like a jump to the anti-cheat.
				s.lobby.MarkUnstable(c.client)
			}
			switch {
			case lost > racingGrace, lost > idleGrace && !s.lobby.InRace(c.client):
				reason = "network path lost"
				break loop
			case peer.overflowed():
				reason = "flooding"
				s.closeFlooder(c)
				break loop
			case !peer.isOpen() && now.Sub(opened) > openTimeout:
				reason = "channels never opened"
				break loop
			case peer.isOpen() && now.Sub(last) > s.opts.ReadTimeout:
				reason = "nothing received"
				break loop
			}
		}
	}
	if reason == "" {
		reason = peer.endReason()
	}
	name, phase := s.lobby.Describe(c.client)
	s.log.Info("race connection ended", "player", name, "phase", phase, "reason", reason,
		"silentMs", time.Since(last).Milliseconds(), "openMs", time.Since(opened).Milliseconds(),
		"pathLosses", peer.lossCount())
	c.terminate()
	s.disconnect(c)
	s.mu.Lock()
	delete(s.conns, c)
	delete(s.sessions, peer.session)
	s.mu.Unlock()
}

// rtcMessage is one received data channel message.
type rtcMessage struct {
	kind int
	data []byte
}

// rtcPeer is a connection's PeerConnection and data channels (its link).
type rtcPeer struct {
	pc      *webrtc.PeerConnection
	control *webrtc.DataChannel
	motion  *webrtc.DataChannel
	limit   uint64

	inbox chan rtcMessage
	ended chan struct{}

	session     string     // the secret that lets the browser restart ICE
	negotiating sync.Mutex // one offer at a time

	mu      sync.Mutex
	open    bool
	flooded bool
	stopped bool
	lostAt  time.Time // since when the path is lost; zero while it is not
	losses  int       // times ICE lost the path
	reason  string    // why the peer ended
}

func newRTCPeer(api *webrtc.API, opts Options) (*rtcPeer, error) {
	pc, err := api.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		return nil, err
	}
	yes, no := true, false
	controlID, motionID, retransmits := uint16(0), uint16(1), uint16(0)
	control, err := pc.CreateDataChannel("control", &webrtc.DataChannelInit{
		Negotiated: &yes, ID: &controlID, Ordered: &yes})
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	motion, err := pc.CreateDataChannel("motion", &webrtc.DataChannelInit{
		Negotiated: &yes, ID: &motionID, Ordered: &no, MaxRetransmits: &retransmits})
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	p := &rtcPeer{pc: pc, control: control, motion: motion, limit: uint64(opts.SendBufferLimit),
		inbox: make(chan rtcMessage, rtcInbox), ended: make(chan struct{}), session: rand.Text()}
	control.OnOpen(func() {
		p.mu.Lock()
		p.open = true
		p.mu.Unlock()
	})
	control.OnClose(func() { p.end("control channel closed by the browser") })
	control.OnMessage(func(message webrtc.DataChannelMessage) {
		if !message.IsString {
			p.end("binary control message") // the control channel carries JSON text only
			return
		}
		p.deliver(rtcMessage{kind: websocket.TextMessage, data: message.Data}, true)
	})
	motion.OnMessage(func(message webrtc.DataChannelMessage) {
		if message.IsString {
			return
		}
		p.deliver(rtcMessage{kind: websocket.BinaryMessage, data: message.Data}, false)
	})
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		switch state {
		case webrtc.PeerConnectionStateClosed:
			p.end("peer " + state.String())
		case webrtc.PeerConnectionStateDisconnected, webrtc.PeerConnectionStateFailed:
			// Failed too can come back: an ICE restart revives it.
			p.mu.Lock()
			if p.lostAt.IsZero() && p.open {
				p.losses++
				p.lostAt = time.Now()
			}
			neverOpened := !p.open
			p.mu.Unlock()
			if neverOpened && state == webrtc.PeerConnectionStateFailed {
				p.end("peer " + state.String())
			}
		case webrtc.PeerConnectionStateConnected:
			p.mu.Lock()
			p.lostAt = time.Time{}
			p.mu.Unlock()
		}
	})
	return p, nil
}

// answer applies the browser's offer and returns the node's answer with
// every candidate gathered.
func (p *rtcPeer) answer(offer string) (string, error) {
	p.negotiating.Lock()
	defer p.negotiating.Unlock()
	if !strings.Contains(offer, "m=application") {
		return "", errors.New("offer without data channels")
	}
	if err := p.pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		return "", err
	}
	answer, err := p.pc.CreateAnswer(nil)
	if err != nil {
		return "", err
	}
	gathered := webrtc.GatheringCompletePromise(p.pc)
	if err := p.pc.SetLocalDescription(answer); err != nil {
		return "", err
	}
	select {
	case <-gathered:
	case <-time.After(gatherTimeout):
	}
	local := p.pc.LocalDescription()
	if local == nil {
		return "", errors.New("no local description")
	}
	return local.SDP, nil
}

// deliver hands a message to the reader without blocking the SCTP stack:
// a full inbox drops motion frames and, for commands, marks the client as
// flooding.
func (p *rtcPeer) deliver(message rtcMessage, command bool) {
	select {
	case p.inbox <- message:
	default:
		if command {
			p.mu.Lock()
			p.flooded = true
			p.mu.Unlock()
		}
	}
}

func (p *rtcPeer) endReason() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.reason
}

func (p *rtcPeer) lossCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.losses
}

// lostFor is how long the path has been lost; 0 while it works.
func (p *rtcPeer) lostFor(now time.Time) time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lostAt.IsZero() {
		return 0
	}
	return max(now.Sub(p.lostAt), 1)
}

func (p *rtcPeer) hasEnded() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stopped
}

func (p *rtcPeer) end(reason string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped {
		return
	}
	p.stopped = true
	p.reason = reason
	close(p.ended)
}

func (p *rtcPeer) isOpen() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.open
}

func (p *rtcPeer) overflowed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.flooded
}

// write sends a command or event on the control channel and a motion frame
// on the motion channel (dropped while the channel is not open or still
// busy with older frames).
func (p *rtcPeer) write(f frame) error {
	if f.kind == websocket.BinaryMessage {
		if p.motion.ReadyState() != webrtc.DataChannelStateOpen || p.motion.BufferedAmount() > motionBuffered {
			return nil
		}
		if err := p.motion.Send(f.data); err != nil && p.motion.ReadyState() == webrtc.DataChannelStateOpen {
			return err
		}
		return nil
	}
	if p.control.BufferedAmount() > p.limit {
		return errRTCSendBuffer
	}
	return p.control.SendText(string(f.data))
}

// ping is not needed: ICE keepalives (SetICETimeouts) watch the path.
func (p *rtcPeer) ping() error { return nil }

// sendClose has no reason to send (a data channel has none), but it gives
// the control channel up to a second to deliver what was written before
// (the event saying why): closing aborts the SCTP association, which drops
// unacknowledged data.
func (p *rtcPeer) sendClose(int, string) {
	deadline := time.Now().Add(time.Second)
	for p.control.ReadyState() == webrtc.DataChannelStateOpen && p.control.BufferedAmount() > 0 &&
		time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
}

func (p *rtcPeer) close() error {
	p.end("closed by the node")
	// Closing waits for the SCTP shutdown; the caller may hold no lock.
	go func() { _ = p.pc.Close() }()
	return nil
}
