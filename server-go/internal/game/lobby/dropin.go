package lobby

import (
	"net/http"
	"slices"
	"time"

	"kartsim/internal/game/itemmode"
	"kartsim/internal/shared/contract"
)

// Dropping in (not in Java): a player who comes into a room mid-race (also
// one whose browser reloaded), or who is too slow to load, need not wait for
// the next race. It drives the running race on its own: it loads, gets its
// own countdown and sees the racers, while nothing changes for them. They do
// not see it, it has no place in the results and earns nothing, so the frozen
// roster every racer's browser was built on stays as it is.
//
// Each such player has a dropIn. The room snapshots it gets (snapshotFor)
// show the race with itself in it, in its own phase; the race commands that
// need a race of its own (items, team gauge, award motions) run on solo, a
// race with only this player.
type dropIn struct {
	self     obj // its roster entry
	name     string
	solo     *room
	roster   map[string]bool // the racers its browser knows, frozen like the roster
	loaded   bool
	returned bool
	finish   *finishRow
	startAt  int64 // of its own countdown; 0 until loaded
}

// dropInGameplays are the modes a race can be driven in alone; the others
// depend on every racer (teams, runner, arena), so newcomers wait there.
var dropInGameplays = []string{"ordinary", "grip", "item"}

// dropInOpen reports whether a newcomer may still drive r's race.
func dropInOpen(r *room) bool {
	return r.race != nil && slices.Contains(dropInGameplays, r.gameplay) && r.race.finishDeadline == nil &&
		(r.phase == "loading" || r.phase == "countdown" || r.phase == "racing")
}

// dropIn returns c's dropIn in r's race, or nil.
func (r *room) dropIn(playerID string) *dropIn {
	if r.race == nil {
		return nil
	}
	return r.race.dropIns[playerID]
}

// addDropIn lets m, a member of r, drive the running race alone.
func (l *Lobby) addDropIn(r *room, m *member) {
	rc := r.race
	d := &dropIn{self: m.snapshot(), name: m.name, roster: map[string]bool{}}
	for i, id := range rc.rosterIDs {
		// A racer who left gave up its seat, maybe to this player.
		if id != m.playerID && r.member(id) != nil && rc.startSlots[i] != m.slot {
			d.roster[id] = true
		}
	}
	solo := &race{
		id: rc.id, channelName: rc.channelName, gameplay: rc.gameplay, trackID: rc.trackID,
		roster: []obj{d.self}, rosterIDs: []string{m.playerID}, startSlots: []int{m.slot},
		rosterAccounts: map[string]string{m.playerID: m.accountID}, rosterNames: map[string]string{m.playerID: m.name},
		rosterTeams: map[string]int{m.playerID: m.team},
		giantStates: map[string]giantState{}, progress: map[string]float64{}, teamChargeSequences: map[string]int{},
		teamGaugeSequences: map[int]int{}, teamGaugeTargets: map[int]float64{}, current: map[string]routeSample{},
		itemSequences: map[string]int{}, perfectStart: map[string]bool{}, lapTrailed: map[string]bool{},
	}
	if m.equipment != nil {
		solo.rosterEquipment = append(solo.rosterEquipment, m.equipment)
	}
	d.solo = &room{id: r.id, gameplay: r.gameplay, mode: r.mode, speed: r.speed, phase: "loading",
		members: []*member{m}, race: solo}
	// Without the changer cards: they are paid for from the results.
	l.startItemRace(d.solo, solo, &ownershipCheck{changers: map[string]itemmode.Changers{}})
	if rc.dropIns == nil {
		rc.dropIns = map[string]*dropIn{}
	}
	rc.dropIns[m.playerID] = d
	l.log.Info("player drops into the race", "room", r.id, "race", rc.id, "phase", r.phase, "player", m.name)
}

// dropInCommand runs the race commands that differ for a drop-in; handled is
// false for every other command and player.
func (l *Lobby) dropInCommand(c *Client, typ string, in Request) (reply obj, handled bool, err error) {
	switch typ {
	case "loaded", "load-failed", "finish", "return-room":
	default:
		return nil, false, nil
	}
	r := l.rooms[c.roomID]
	if r == nil || r.dropIn(c.playerID) == nil {
		return nil, false, nil
	}
	if r, err = l.memberRoom(c, in); err != nil {
		return nil, true, err
	}
	raceID, err := in.text("raceId", 1, 64)
	if err != nil {
		return nil, true, err
	}
	if r.race.id != raceID {
		return nil, true, fail(http.StatusBadRequest, "RACE_NOT_FOUND")
	}
	d := r.dropIn(c.playerID)
	switch typ {
	case "loaded":
		if d.loaded || r.phase == "finished" {
			return nil, true, fail(http.StatusBadRequest, "RACE_NOT_LOADING")
		}
		l.startDropIn(r, c, d)
	case "load-failed":
		if d.loaded {
			return nil, true, fail(http.StatusBadRequest, "RACE_NOT_LOADING")
		}
		l.log.Warn("drop-in failed to load", "room", r.id, "race", raceID, "player", c.name, "track", r.race.trackID)
		delete(r.race.dropIns, c.playerID)
	case "finish":
		if d.solo.phase != "racing" || d.finish != nil {
			return nil, true, fail(http.StatusBadRequest, "RACE_NOT_RUNNING")
		}
		elapsed, err := in.integer("elapsedMs", 0, 1<<31-1)
		if err != nil {
			return nil, true, err
		}
		d.finish = &finishRow{playerID: c.playerID, elapsedMs: elapsed}
		l.log.Info("drop-in finished", "room", r.id, "race", raceID, "player", c.name, "elapsedMs", elapsed)
	case "return-room":
		if r.phase != "finished" {
			return nil, true, fail(http.StatusBadRequest, "RACE_NOT_FINISHED")
		}
		d.returned = true
	}
	r.revision++
	l.broadcastRoom(r, c)
	return l.roomReplyFor(r, c.playerID), true, nil
}

// startDropIn begins the player's own countdown.
func (l *Lobby) startDropIn(r *room, c *Client, d *dropIn) {
	d.loaded = true
	d.startAt = l.clock.Now() + countdownLeadMs
	solo := d.solo.race
	solo.startAt, solo.loadedIDs = &d.startAt, []string{c.playerID}
	d.solo.phase = "countdown"
	l.log.Info("drop-in loaded", "room", r.id, "race", r.race.id, "player", c.name)
	roomID, raceID, playerID := r.id, r.race.id, c.playerID
	running := func() *room {
		r := l.rooms[roomID]
		if r == nil || r.race == nil || r.race.id != raceID || r.race.dropIns[playerID] != d ||
			r.phase == "finished" {
			return nil
		}
		return r
	}
	if solo.items != nil {
		// Its first slots, after the snapshot announcing the countdown.
		l.schedule(100*time.Millisecond, func() {
			if running() != nil {
				solo.itemStartPending = true
				l.flushItemStart(d.solo)
			}
		})
	}
	l.schedule(countdownLeadMs*time.Millisecond, func() {
		if r := running(); r != nil {
			d.solo.phase = "racing"
			r.revision++
			l.broadcastRoom(r, nil)
		}
	})
}

// snapshotFor is the room as playerID sees it: everyone's snapshot, but a
// drop-in's own race.
func (r *room) snapshotFor(playerID string) obj {
	d := r.dropIn(playerID)
	if d == nil {
		return r.snapshot()
	}
	if r.phase == "finished" && d.solo.phase != "racing" {
		// The race ended before it started: it waits like any late joiner
		// (a racer who was too slow is in the roster and not loaded).
		return r.snapshot()
	}
	seen := *r
	view := *r.race
	knows := func(id string) bool { return d.roster[id] }
	view.roster, view.rosterIDs, view.startSlots = nil, nil, nil
	for i, id := range r.race.rosterIDs {
		if knows(id) {
			view.roster = append(view.roster, r.race.roster[i])
			view.rosterIDs = append(view.rosterIDs, id)
			view.startSlots = append(view.startSlots, r.race.startSlots[i])
		}
	}
	view.roster = append(view.roster, d.self)
	view.rosterIDs = append(view.rosterIDs, playerID)
	view.startSlots = append(view.startSlots, d.solo.race.startSlots[0])
	view.loadedIDs = filterIDs(r.race.loadedIDs, knows)
	view.returnedIDs = filterIDs(r.race.returnedIDs, knows)
	view.finishes, view.results = nil, nil
	for _, f := range r.race.finishes {
		if knows(f.playerID) {
			view.finishes = append(view.finishes, f)
		}
	}
	if len(view.finishes) == 0 && r.phase != "finished" {
		// Its first finisher left the room; the deadline needs one.
		view.finishDeadline = nil
	}
	view.startAt = nil
	seen.phase = "loading"
	if d.loaded {
		view.loadedIDs = append(view.loadedIDs, playerID)
		view.startAt = &d.startAt
		seen.phase = d.solo.phase
	}
	if d.finish != nil {
		view.finishes = append(view.finishes, *d.finish)
		if view.finishDeadline == nil {
			// Nobody else is home yet: no finish window, the race goes on.
			view.finishes = view.finishes[:len(view.finishes)-1]
		}
	}
	if r.phase == "finished" {
		seen.phase = "finished"
		for _, row := range r.race.results {
			if knows(row.playerID) {
				row.rank = len(view.results) + 1
				view.results = append(view.results, row)
			}
		}
		own := resultRow{playerID: playerID, rank: len(view.results) + 1}
		if d.finish != nil {
			own.elapsedMs = &d.finish.elapsedMs
		}
		view.results = append(view.results, own)
		if d.returned {
			view.returnedIDs = append(view.returnedIDs, playerID)
		}
	}
	seen.race = &view
	return seen.snapshot()
}

func filterIDs(ids []string, keep func(string) bool) []string {
	var kept []string
	for _, id := range ids {
		if keep(id) {
			kept = append(kept, id)
		}
	}
	return kept
}

func (l *Lobby) roomReplyFor(r *room, playerID string) obj {
	return obj{{"type", "room"}, {"room", r.snapshotFor(playerID)}}
}

// relayToDropIns shows a racer's motion frame to the drop-ins that drive;
// the frame's recipient mask cannot name them.
func (l *Lobby) relayToDropIns(r *room, sender *member, frame []byte) {
	for id, d := range r.race.dropIns {
		if !d.loaded || !d.roster[sender.playerID] {
			continue
		}
		if recipient := l.clients[id]; recipient != nil {
			recipient.sink.Binary(frame)
		}
	}
}

// ---- joining a room that races on a node ----

// admitToRace sends a member who joined an away room (in the lobby) its
// ticket for the race, once the node is known.
func (l *Lobby) admitToRace(roomID, playerID string) {
	r := l.rooms[roomID]
	if r == nil || r.away == nil || r.away.node.NodeID == "" {
		return // back already, or handedOff admits it
	}
	m, session := r.member(playerID), l.clients[playerID]
	if m == nil || session == nil {
		return
	}
	token := l.home.LateTicket(r.away.handoffID, contract.RoomMember{PlayerID: m.playerID, Name: m.name,
		AccountID: m.accountID, GM: m.gm})
	if token == "" {
		return // the room is about to come back
	}
	node := r.away.node
	session.emit(encode(obj{{"type", "race-host"}, {"roomId", r.id}, {"nodeId", node.NodeID},
		{"name", node.Name}, {"origin", node.Origin}, {"ticket", token}}))
}

// seatNewcomer gives a player whose race ticket names no racer of r a seat
// on the node, and the running race when it can still be driven. The lobby
// checked the password and that there was room.
func (l *Lobby) seatNewcomer(c *Client, r *room) *member {
	preferred := 0
	if r.mode == "team" {
		preferred = preferredTeam(r)
	}
	slot := availableSlot(r, preferred)
	if len(r.members) >= r.capacity || slot < 0 || c.equipment == nil {
		return nil
	}
	team := 0
	if r.mode == "team" {
		team = 2
		if slot < 4 {
			team = 1
		}
	}
	m := &member{playerID: c.playerID, name: c.name, accountID: c.accountID, gm: c.gm, slot: slot, team: team,
		equipment: c.equipment, initial: c.initial}
	r.members = append(r.members, m)
	if dropInOpen(r) {
		l.addDropIn(r, m)
	}
	r.revision++
	l.broadcastRoom(r, c)
	return m
}

// replaceRacer ends the node session an account left behind (its browser
// crashed or reloaded, so the connection still waits for its path) when the
// same account comes back with a race ticket.
func (l *Lobby) replaceRacer(accountID, name string) {
	for id, old := range l.clients {
		if !old.lobbyHeld || old.CityLine() != 0 || accountID == "" || old.accountID != accountID {
			continue
		}
		l.log.Info("racer came back on a new connection", "player", name)
		if old.roomID != "" {
			l.leaveInternal(old, nil)
		}
		delete(l.clients, id)
		if closer, ok := old.sink.(Closer); ok {
			closer.Close(ConflictCloseCode, "replaced by a new connection")
		}
	}
}
