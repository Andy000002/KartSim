package lobby

import (
	"testing"
	"time"
)

// With KART_LATENCY_PROBES on, a racing room gets probes; a reply is measured
// and broadcast as {"type":"latency"} to the room.
func TestLatencyProbeAndReply(t *testing.T) {
	latencyProbesEnabled = true
	defer func() { latencyProbesEnabled = false }()
	h := newHarness(t)
	alice, bob := h.connect("Alice"), h.connect("Bob")
	room := h.joinAndReady([]*Client{alice, bob},
		h.create([]*Client{alice, bob}, "ordinary", "speedIndiCombine", 2))
	roomID := room["roomId"].(string)
	room = h.command(alice, map[string]any{"type": "start", "roomId": roomID, "revision": room["revision"]})
	raceID := raceOf(room)["raceId"].(string)
	h.must(alice, map[string]any{"type": "loaded", "roomId": roomID, "raceId": raceID})
	h.must(bob, map[string]any{"type": "loaded", "roomId": roomID, "raceId": raceID})
	h.clock.Advance(countdown)
	probe := h.sink(alice).last(t)
	assertEqual(t, probe["type"], "latency-probe")
	h.clock.Advance(35 * time.Millisecond)
	h.must(alice, map[string]any{"type": "latency-reply", "roomId": roomID, "raceId": raceID, "nonce": probe["nonce"]})
	event := h.sink(bob).last(t)
	assertEqual(t, event["type"], "latency")
	assertEqual(t, event["playerId"], alice.playerID)
	if ms, _ := event["latencyMs"].(float64); ms < 35 || ms > 100 {
		t.Fatalf("latencyMs = %v", event["latencyMs"])
	}
	// A stale nonce is ignored without an error.
	h.must(alice, map[string]any{"type": "latency-reply", "roomId": roomID, "raceId": raceID, "nonce": "old"})
}
