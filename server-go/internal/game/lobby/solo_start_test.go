package lobby

import (
	"testing"
	"time"
)

// A host alone in a room starts at once and races to the results.
func TestHostAloneStartsAndFinishes(t *testing.T) {
	for _, tc := range []struct{ gameplay, channel string }{
		{"ordinary", "speedIndiCombine"}, {"ordinary", "speedIndiInfinit"}, {"item", "itemIndiCombine"},
		{"ordinary", "speedTeamCombine"}, {"ordinary", "speedTeamInfinit"}, {"item", "itemTeamCombine"},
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
// host may start alone again.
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
}

// The special modes' player counts do not apply to a host alone either.
func TestHostAloneStartsEverySpecialMode(t *testing.T) {
	for _, tc := range []struct{ gameplay, channel string }{
		{"grip", "speedIndiCombine"}, {"giant", "speedIndiCombine"}, {"rp", "speedIndiCombine"},
		{"lte", "speedIndiCombine"}, {"lte", "speedTeamCombine"}, {"roadblock", "speedIndiCombine"},
		{"brave", "speedTeamCombine"}, {"deathmatch", "speedTeamCombine"},
	} {
		t.Run(tc.gameplay+"-"+tc.channel, func(t *testing.T) {
			h := newHarness(t)
			host := h.connect("Host")
			roomID, raceID := h.startRace([]*Client{host}, tc.gameplay, tc.channel, 8)
			assertEqual(t, raceSeen(t, h, host)["phase"], "racing")
			if tc.gameplay == "deathmatch" {
				h.clock.Advance(deathmatchLimitMs * time.Millisecond)
			} else {
				h.clock.Advance(60 * time.Second)
				h.must(host, finishRequest(roomID, raceID, 60_000))
			}
			room := h.command(host, map[string]any{"type": "return-room", "roomId": roomID, "raceId": raceID})
			assertEqual(t, room["phase"], "open")
		})
	}
}
