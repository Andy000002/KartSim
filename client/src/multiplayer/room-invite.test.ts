import assert from "node:assert/strict";
import test from "node:test";
import { currentInviteText, encodeInvite, inviteDisplayText, parseInvite, receiveInvite, setInviteLobby,
  type InviteLobby } from "./room-invite";

const ROOM = "17f93da2-f816-4e4b-aa12-df2c90371f47";
const settle = () => new Promise(resolve => setTimeout(resolve, 5));
function lobby(changes: Partial<InviteLobby> = {}) {
  const joined: unknown[] = [];
  return { joined, disposed: false, connected: true, busy: false, state: {} as InviteLobby["state"],
    join: async (room: unknown) => { joined.push(room); }, ...changes };
}

test("an invitation round-trips within the 30 character chat limit", () => {
  for (const locked of [false, true]) {
    const text = encodeInvite(ROOM, locked)!;
    assert.ok([...text].length <= 30, text);
    assert.deepEqual(parseInvite(text), { roomId: ROOM, locked });
    assert.notEqual(inviteDisplayText(text), text);
  }
  assert.equal(parseInvite("邀請你來玩"), undefined);
  assert.equal(parseInvite("邀請你來玩吧[aaaaaaaaaaaaaaaaaaaaaa]"), undefined);
  assert.equal(inviteDisplayText("hello"), "hello");
});

test("accepting joins now in the lobby, or once a lobby connects", async () => {
  const text = encodeInvite(ROOM, true)!;
  let asked = 0;
  const yes = async () => { asked++; return true; };
  receiveInvite({ text }, "Meow", yes);
  await settle();
  const first = lobby();
  setInviteLobby(first);
  await settle();
  assert.deepEqual(first.joined, [{ roomId: ROOM, locked: true, count: 0, capacity: 8 }]);
  receiveInvite({ text }, "Meow", yes);
  await settle();
  assert.equal(first.joined.length, 2);
  receiveInvite({ text }, "Meow", async () => false);
  await settle();
  assert.equal(first.joined.length, 2);
  first.state.room = { roomId: ROOM, locked: false };
  receiveInvite({ text }, "Meow", yes);
  await settle();
  assert.equal(asked, 2, "a player in a room is not interrupted");
  assert.deepEqual(parseInvite(currentInviteText()!), { roomId: ROOM, locked: false });
  first.disposed = true;
  assert.equal(currentInviteText(), undefined);
});
