import assert from "node:assert/strict";
import test from "node:test";
import { bindHostAbort } from "./host-abort";

const settle = () => new Promise(resolve => setTimeout(resolve, 5));
const escape = () => Object.assign(new Event("keydown", { cancelable: true }), { code: "Escape", repeat: false });
function fixture(answer = true) {
  const sent: unknown[] = []; let asked = 0;
  const target = new EventTarget(), race = new AbortController();
  const host = { options: { status() {} }, playerId: "me",
    client: { request: async (message: Record<string, unknown>) => { sent.push(message); } },
    state: { room: { roomId: "r", hostId: "me", phase: "racing", race: { raceId: "x" } } } };
  bindHostAbort(host, "r", "x", race.signal, { target, ask: async () => { asked++; return answer; } });
  return { host, target, race, sent, asked: () => asked };
}

test("the host's Escape stops the race after a yes", async () => {
  const f = fixture();
  f.target.dispatchEvent(escape());
  f.target.dispatchEvent(escape());
  await settle();
  assert.equal(f.asked(), 1);
  assert.deepEqual(f.sent, [{ type: "abort-race", roomId: "r", raceId: "x" }]);
});

test("others, a no, a finished race and a released race send nothing", async () => {
  const no = fixture(false); no.target.dispatchEvent(escape()); await settle();
  assert.deepEqual([no.asked(), no.sent.length], [1, 0]);
  const guest = fixture(); guest.host.state.room.hostId = "other"; guest.target.dispatchEvent(escape()); await settle();
  const done = fixture(); done.host.state.room.phase = "finished"; done.target.dispatchEvent(escape()); await settle();
  const gone = fixture(); gone.race.abort(); gone.target.dispatchEvent(escape()); await settle();
  assert.deepEqual([guest.asked(), done.asked(), gone.asked()], [0, 0, 0]);
});
