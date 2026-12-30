package lobby

import (
	"testing"
	"time"
)

// A host alone in an individual room starts at once and races to the results.
func TestHostAloneStartsAndFinishes(t *testing.T) {
	for _, tc := range []struct{ gameplay, channel string }{
		{"ordinary", "speedIndiCombine"}, {"ordinary", "speedIndiInfinit"}, {"item", "itemIndiCombine"},
	} {
		h := newHarness(t)
		host := h.connect("Host")
		roomID, raceID := h.startRace([]*Client{host}, tc.gameplay, tc.channel, 4)
		h.clock.Advance(60 * time.Second)
		room := h.command(host, finishRequest(roomID, raceID, 60_000))
		assertEqual(t, room["phase"], "finished")
		assertEqual(t, len(list(raceOf(room)["results"])), 1)
		room = h.command(host, map[string]any{"type": "return-room", "roomId": roomID, "raceId": raceID})
		assertEqual(t, room["phase"], "open")
	}
}

// With anyone else in the room, everyone must be ready; once they leave the
// host may start alone again. A team room never starts with one player.
func TestStartNeedsEveryoneElseReady(t *testing.T) {
	h := newHarness(t)
	host, bob, carol := h.connect("Host"), h.connect("Bob"), h.connect("Carol")
	roomID := h.create([]*Client{host}, "ordinary", "speedIndiCombine", 4)["roomId"]
	h.command(bob, map[string]any{"type": "join", "roomId": roomID})
	assertEqual(t, h.startError(host, roomID), "PLAYERS_NOT_READY")
	h.command(carol, map[string]any{"type": "join", "roomId": roomID})
	h.command(bob, map[string]any{"type": "ready", "roomId": roomID, "ready": true})
	assertEqual(t, h.startError(host, roomID), "PLAYERS_NOT_READY")
	h.must(carol, map[string]any{"type": "leave", "roomId": roomID})
	h.must(bob, map[string]any{"type": "leave", "roomId": roomID})
	room := h.command(host, map[string]any{"type": "changing", "roomId": roomID, "changing": false})
	room = h.command(host, map[string]any{"type": "start", "roomId": roomID, "revision": room["revision"]})
	assertEqual(t, room["phase"], "loading")

	dave := h.connect("Dave")
	team := h.create([]*Client{dave}, "ordinary", "speedTeamCombine", 4)
	assertEqual(t, h.startError(dave, team["roomId"]), "NOT_ENOUGH_PLAYERS")
}
