package lobby

import (
	"testing"
	"time"
)

// raceSeen is the last room snapshot c got.
func raceSeen(t *testing.T, h *harness, c *Client) map[string]any {
	t.Helper()
	events := h.sink(c).events(t)
	for i := len(events) - 1; i >= 0; i-- {
		if events[i]["type"] == "room" {
			return object(events[i]["room"])
		}
	}
	t.Fatal("no room snapshot")
	return nil
}

func ids(value any) []string {
	var out []string
	for _, entry := range list(value) {
		switch v := entry.(type) {
		case string:
			out = append(out, v)
		case map[string]any:
			out = append(out, v["playerId"].(string))
		}
	}
	return out
}

func startedOnNode(t *testing.T, gameplay, channel string) (g *globalLobby, roomID string, raceID any, racers []*Client) {
	t.Helper()
	g = newGlobalLobby(t)
	players := g.home.connectN(2)
	room := g.home.joinAndReady(players, g.home.create(players, gameplay, channel, 4))
	roomID = room["roomId"].(string)
	g.home.command(players[0], map[string]any{"type": "start", "roomId": roomID, "revision": room["revision"]})
	for i, p := range players {
		c, _, nodeRoom := g.enterNode([]string{"Player0", "Player1"}[i], g.raceHost(p)["ticket"].(string))
		racers = append(racers, c)
		raceID = raceOf(nodeRoom)["raceId"]
	}
	return g, roomID, raceID, racers
}

// A room racing on a node takes newcomers: they load, get their own
// countdown, drive and finish, while the racers' race stays as it was.
func TestJoiningARaceOnTheNode(t *testing.T) {
	g, roomID, raceID, racers := startedOnNode(t, "ordinary", "speedIndiCombine")
	race := func(typ string) map[string]any {
		return map[string]any{"type": typ, "roomId": roomID, "raceId": raceID}
	}
	for _, c := range racers {
		g.node.command(c, race("loaded"))
	}
	g.node.clock.Advance(countdown + 20*time.Second)

	carol := g.home.connect("Carol")
	joined := g.home.must(carol, map[string]any{"type": "join", "roomId": roomID})
	if joined["type"] != "room" {
		t.Fatalf("join: %v", joined)
	}
	g.home.clock.Advance(time.Second)
	node, _, seen := g.enterNode("Carol", g.raceHost(carol)["ticket"].(string))
	mine := raceOf(seen)
	if seen["phase"] != "loading" || mine["startAt"] != nil || len(ids(mine["roster"])) != 3 || len(ids(mine["loadedIds"])) != 2 {
		t.Fatalf("newcomer's room %v", seen)
	}
	theirs := raceSeen(t, g.node, racers[0])
	if theirs["phase"] != "racing" || len(ids(raceOf(theirs)["roster"])) != 2 || len(list(theirs["members"])) != 3 {
		t.Fatalf("racer's room %v", theirs)
	}
	if code := g.node.errorCode(node, map[string]any{"type": "finish", "roomId": roomID, "raceId": raceID, "elapsedMs": 1}); code != "RACE_NOT_RUNNING" {
		t.Fatalf("finish before the start: %s", code)
	}
	seen = g.node.command(node, race("loaded"))
	if seen["phase"] != "countdown" || raceOf(seen)["startAt"] == nil || len(ids(raceOf(seen)["loadedIds"])) != 3 {
		t.Fatalf("newcomer's countdown %v", seen)
	}
	g.node.clock.Advance(countdown)
	if seen = raceSeen(t, g.node, node); seen["phase"] != "racing" {
		t.Fatalf("newcomer's race %v", seen)
	}

	for i, c := range racers {
		g.node.command(c, map[string]any{"type": "finish", "roomId": roomID, "raceId": raceID, "elapsedMs": 60_000 + i})
	}
	seen = raceSeen(t, g.node, node)
	results := list(raceOf(seen)["results"])
	if seen["phase"] != "finished" || len(results) != 3 || object(results[2])["playerId"] != node.playerID ||
		object(results[2])["elapsedMs"] != nil {
		t.Fatalf("newcomer's results %v", seen)
	}
	settled := g.node.recorder.settlements()
	if len(settled) != 1 || len(settled[0].Results) != 2 {
		t.Fatalf("settlement %+v", settled)
	}
	g.node.command(node, race("return-room"))
	for _, c := range racers {
		g.node.must(c, race("return-room"))
	}
	returns := g.fakes.returned()
	if len(returns) != 1 || len(returns[0].Room.Members) != 3 {
		t.Fatalf("returns %+v", returns)
	}
	g.home.lobby.ReturnHome(returns[0].HandoffID, returns[0].Room, "")
	if back := raceSeen(t, g.home, carol); back["phase"] != "open" || len(list(back["members"])) != 3 {
		t.Fatalf("back home %v", back)
	}
}

// A newcomer to an item race has item boxes of its own.
func TestJoiningAnItemRace(t *testing.T) {
	g, roomID, raceID, racers := startedOnNode(t, "item", "itemIndiCombine")
	for _, c := range racers {
		g.node.command(c, map[string]any{"type": "loaded", "roomId": roomID, "raceId": raceID})
	}
	g.node.clock.Advance(countdown + time.Second)
	carol := g.home.connect("Carol")
	g.home.must(carol, map[string]any{"type": "join", "roomId": roomID})
	g.home.clock.Advance(time.Second)
	node, _, _ := g.enterNode("Carol", g.raceHost(carol)["ticket"].(string))
	g.node.command(node, map[string]any{"type": "loaded", "roomId": roomID, "raceId": raceID})
	g.node.clock.Advance(countdown + time.Second)
	before := len(g.node.sink(racers[0]).events(t))
	if reply := g.node.must(node, map[string]any{"type": "item", "action": "slots", "sequence": 1,
		"roomId": roomID, "raceId": raceID}); reply["type"] != "item" || reply["slots"] == nil {
		t.Fatalf("slots %v", reply)
	}
	if len(g.node.sink(racers[0]).events(t)) != before {
		t.Fatal("the racers saw a newcomer's item event")
	}
}

// A racer too slow to load drives on its own once it has loaded.
func TestASlowRacerStillDrives(t *testing.T) {
	g, roomID, raceID, racers := startedOnNode(t, "ordinary", "speedIndiCombine")
	g.node.command(racers[0], map[string]any{"type": "loaded", "roomId": roomID, "raceId": raceID})
	g.node.clock.Advance(91 * time.Second)
	if seen := raceSeen(t, g.node, racers[0]); seen["phase"] != "countdown" {
		t.Fatalf("the others' race %v", seen)
	}
	if seen := raceSeen(t, g.node, racers[1]); seen["phase"] != "loading" || len(ids(raceOf(seen)["roster"])) != 2 {
		t.Fatalf("the slow racer's room %v", seen)
	}
	if seen := g.node.command(racers[1], map[string]any{"type": "loaded", "roomId": roomID, "raceId": raceID}); seen["phase"] != "countdown" {
		t.Fatalf("the slow racer's countdown %v", seen)
	}
}

// Once somebody has finished, the race is as good as over: newcomers wait.
func TestJoiningAtTheEndWaits(t *testing.T) {
	g, roomID, raceID, racers := startedOnNode(t, "ordinary", "speedIndiCombine")
	for _, c := range racers {
		g.node.command(c, map[string]any{"type": "loaded", "roomId": roomID, "raceId": raceID})
	}
	g.node.clock.Advance(countdown)
	g.node.command(racers[0], map[string]any{"type": "finish", "roomId": roomID, "raceId": raceID, "elapsedMs": 60_000})
	carol := g.home.connect("Carol")
	g.home.must(carol, map[string]any{"type": "join", "roomId": roomID})
	g.home.clock.Advance(time.Second)
	_, _, seen := g.enterNode("Carol", g.raceHost(carol)["ticket"].(string))
	if seen["phase"] != "racing" || len(ids(raceOf(seen)["roster"])) != 2 {
		t.Fatalf("latecomer's room %v", seen)
	}
}
