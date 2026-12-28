package lobby

// Not in the upstream Go node: the race latency probe the browser client
// already understands (client-control-receiver.ts). Every latencyProbeInterval
// during a race the node sends each racer {"type":"latency-probe","nonce"};
// the browser answers with the "latency-reply" command, and the node broadcasts
// {"type":"latency","playerId","latencyMs"} to the room. The race rank board
// then shows "名字（24ms）" for every racer. When the race is over the node logs
// each racer's average and worst round trip.

import (
	"os"
	"strconv"
	"strings"
	"time"
)

const latencyProbeInterval = 2 * time.Second

// latencyProbesEnabled: KART_LATENCY_PROBES=1 on the game node turns the probes
// on (off by default, so upstream behaviour and the tests stay unchanged).
var latencyProbesEnabled = os.Getenv("KART_LATENCY_PROBES") == "1"

type latencyProbe struct {
	nonce  string
	sentAt int64
}

type latencyStats struct {
	name    string
	samples int
	sum     int64
	max     int64
}

// startLatencyProbes begins probing a race that just entered "racing".
func (l *Lobby) startLatencyProbes(r *room) {
	if !latencyProbesEnabled || r.race == nil {
		return
	}
	l.probeLatency(r.id, r.race.id)
}

// probeLatency sends one probe to every racer and schedules the next one. Once
// the race is no longer running it logs the race's latency summary instead.
func (l *Lobby) probeLatency(roomID, raceID string) {
	r := l.rooms[roomID]
	if r == nil || r.race == nil || r.race.id != raceID || r.phase != "racing" {
		l.finishLatencyProbes(roomID, raceID)
		return
	}
	if l.latencyProbes == nil {
		l.latencyProbes = map[string]latencyProbe{}
	}
	now := l.clock.Now()
	for _, id := range racers(r) {
		c := l.clients[id]
		if c == nil {
			continue
		}
		nonce := newUUID()
		l.latencyProbes[raceID+"/"+id] = latencyProbe{nonce: nonce, sentAt: now}
		c.emit(encode(obj{{"type", "latency-probe"}, {"roomId", r.id}, {"raceId", raceID}, {"nonce", nonce}}))
	}
	l.schedule(latencyProbeInterval, func() { l.probeLatency(roomID, raceID) })
}

// latencyReply measures one racer's round trip and tells the room.
func (l *Lobby) latencyReply(c *Client, in Request) (obj, error) {
	r, err := l.raceRoom(c, in)
	if err != nil {
		return nil, err
	}
	nonce, err := in.text("nonce", 1, 64)
	if err != nil {
		return nil, err
	}
	key := r.race.id + "/" + c.playerID
	probe, ok := l.latencyProbes[key]
	if !ok || probe.nonce != nonce {
		// A late answer to an older probe: ignore it quietly.
		return obj{{"type", "ok"}}, nil
	}
	delete(l.latencyProbes, key)
	ms := min(max(l.clock.Now()-probe.sentAt, 0), 5_000)

	if l.latencyStats == nil {
		l.latencyStats = map[string]*latencyStats{}
	}
	stats := l.latencyStats[key]
	if stats == nil {
		stats = &latencyStats{name: c.name}
		l.latencyStats[key] = stats
	}
	stats.samples++
	stats.sum += ms
	stats.max = max(stats.max, ms)

	event := obj{{"type", "latency"}, {"roomId", r.id}, {"raceId", r.race.id},
		{"playerId", c.playerID}, {"latencyMs", ms}}
	l.broadcastPeerEvent(r, nil, event)
	return obj{{"type", "ok"}}, nil
}

// finishLatencyProbes drops a finished race's probes and logs its summary.
func (l *Lobby) finishLatencyProbes(roomID, raceID string) {
	prefix := raceID + "/"
	for key := range l.latencyProbes {
		if strings.HasPrefix(key, prefix) {
			delete(l.latencyProbes, key)
		}
	}
	var parts []string
	for key, stats := range l.latencyStats {
		if !strings.HasPrefix(key, prefix) {
			continue
		}
		delete(l.latencyStats, key)
		if stats.samples > 0 {
			parts = append(parts, stats.name+" avg="+itoa(stats.sum/int64(stats.samples))+
				"ms max="+itoa(stats.max)+"ms n="+itoa(int64(stats.samples)))
		}
	}
	if len(parts) > 0 {
		l.log.Info("race latency", "room", roomID, "race", raceID, "racers", strings.Join(parts, "; "))
	}
}

func itoa(v int64) string { return strconv.FormatInt(v, 10) }

// InRace reports whether the connection's player is in a race that loads,
// counts down or runs.
func (l *Lobby) InRace(c *Client) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.rooms[c.roomID]
	if r != nil && r.dropIn(c.playerID) != nil {
		return true
	}
	return r != nil && r.race != nil && r.race.inRoster(c.playerID) && !r.race.isOut(c.playerID) &&
		(r.phase == "loading" || r.phase == "countdown" || r.phase == "racing")
}

// MarkUnstable notes that the connection lost its path for a while: the
// anti-cheat then only records what it finds (cheated).
func (l *Lobby) MarkUnstable(c *Client) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c.unstable = true
}

// Describe names a connection's player and its room's phase (for the log line
// of a lost race connection); both are empty before hello.
func (l *Lobby) Describe(c *Client) (name, phase string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if r := l.rooms[c.roomID]; r != nil {
		phase = r.phase
	}
	return c.name, phase
}
