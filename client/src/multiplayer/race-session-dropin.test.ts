import assert from "node:assert/strict";
import test from "node:test";

import { bindRaceScope, type RaceSessionHost, type SessionRoom } from "./race-session";

const self = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const late = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
const member = (playerId: string, slot: number) => ({ playerId, name: playerId, slot, ready: true, team: null });
const scopeOf = (room: SessionRoom) => {
  const host = { playerId: self, raceLatencies: new Map() } as unknown as RaceSessionHost;
  bindRaceScope(host, room);
  return host.motionScope!;
};
const room = (phase: SessionRoom["phase"], members: string[], loadedIds: string[]): SessionRoom => ({
  roomId: "room", phase, gameplay: "ordinary", members: members.map(member),
  race: { raceId: "race", loadedIds },
});

test("a racer keeps sending to the server for a player who dropped into the race", () => {
  const scope = scopeOf(room("racing", [self, late], [self]));
  assert.equal(scope.recipientMask, 0);
  assert.equal(scope.observeOnServer, true);
});

test("without a drop-in the frames stay direct", () => {
  assert.equal(scopeOf(room("racing", [self, late], [self, late])).observeOnServer, false);
  assert.equal(scopeOf(room("racing", [self], [self])).observeOnServer, false);
  assert.equal(scopeOf(room("loading", [self, late], [self])).observeOnServer, false);
});
