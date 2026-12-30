package lobby

import (
	"testing"
	"time"
)

// Private-server choice: a room with one player waits for friends as long as
// the player likes (upstream closes it after ten minutes).
func TestSoloRoomStaysOpen(t *testing.T) {
	h := newHarness(t)
	host := h.connect("Host")
	room := h.create([]*Client{host}, "ordinary", "speedIndiCombine", 4)
	h.clock.Advance(3 * time.Hour)
	if h.lobby.rooms[room["roomId"].(string)] == nil {
		t.Fatal("room closed while its player waited alone")
	}
}
