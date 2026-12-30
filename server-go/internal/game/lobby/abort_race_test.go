package lobby

import (
	"slices"
	"testing"
	"time"
)

// The host calls a running race off: everyone is back in the open room,
// nothing is recorded, and the race's timers no longer matter.
func TestHostAbortsRace(t *testing.T) {
	h := newHarness(t)
	alice, bob := h.connect("Alice"), h.connect("Bob")
	roomID, raceID := h.startRace([]*Client{alice, bob}, "ordinary", "speedIndiCombine", 2)
	abort := map[string]any{"type": "abort-race", "roomId": roomID, "raceId": raceID}
	assertEqual(t, h.errorCode(bob, abort), "HOST_REQUIRED")
	assertEqual(t, h.errorCode(alice, map[string]any{"type": "abort-race", "roomId": roomID, "raceId": "other"}), "RACE_NOT_FOUND")
	h.command(bob, finishRequest(roomID, raceID, 40_000))
	h.must(alice, abort)
	room := object(h.sink(bob).last(t)["room"])
	assertEqual(t, room["phase"], "open")
	assertEqual(t, room["raceError"], "HOST_CANCELLED")
	assertEqual(t, room["race"], nil)
	assertEqual(t, len(list(room["members"])), 2)
	h.clock.Advance(5 * time.Minute)
	assertEqual(t, len(h.recorder.settlements()), 0)
	assertEqual(t, h.errorCode(alice, abort), "RACE_NOT_FOUND")
}

// A speed room draws from the pool of the card the host picked.
func TestSpeedRandomPools(t *testing.T) {
	l := New(Options{})
	for _, code := range randomTrackCodes {
		seen := map[string]bool{}
		r := &room{gameplay: "ordinary", randomTrackCode: &code}
		for range 400 {
			id := l.chooseTrack(r)
			if !slices.Contains(speedRandomTracks[code], id) || !identifierPattern.MatchString(id) {
				t.Fatalf("code %d drew %q", code, id)
			}
			seen[id] = true
		}
		if len(seen) < 10 {
			t.Fatalf("code %d drew only %d tracks", code, len(seen))
		}
	}
}

// On a game node the called-off race sends the room home with the reason.
func TestHostAbortSendsRoomHome(t *testing.T) {
	g := newGlobalLobby(t)
	players := g.home.connectN(2)
	room := g.home.joinAndReady(players, g.home.create(players, "ordinary", "speedIndiCombine", 4))
	g.home.command(players[0], map[string]any{"type": "start", "roomId": room["roomId"], "revision": room["revision"]})
	aliceNode, _, nodeRoom := g.enterNode("Player0", g.raceHost(players[0])["ticket"].(string))
	g.node.must(aliceNode, map[string]any{"type": "abort-race", "roomId": room["roomId"],
		"raceId": raceOf(nodeRoom)["raceId"]})
	returns := g.fakes.returned()
	if len(returns) != 1 || returns[0].Room == nil || returns[0].Room.RaceError != "HOST_CANCELLED" {
		t.Fatalf("returns %+v", returns)
	}
	g.home.lobby.ReturnHome(returns[0].HandoffID, returns[0].Room, "")
	back := object(g.home.sink(players[1]).last(t)["room"])
	if back["raceError"] != "HOST_CANCELLED" || back["phase"] != "open" || len(list(back["members"])) != 2 {
		t.Fatalf("room %v", back)
	}
}
