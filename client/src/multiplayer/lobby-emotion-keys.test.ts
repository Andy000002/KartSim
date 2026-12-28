import assert from "node:assert/strict";
import test from "node:test";
import { handleLobbyEmotionKey, handleLobbyRoomKey } from "./lobby-room-construction";

const body = { matches: () => false };
/** The emotions sent for a key on `focus`, through the window listener and then the room's. */
function press(code: string, focus: "body" | "button" | "text", open: boolean, changes = {}) {
  const sent: string[] = [];
  let stopped = false;
  const target = focus === "body" ? body : { matches: (selector: string) =>
    focus === "text" || selector.includes(".ks-emotion-panel button") };
  const host = { connected: true, busy: false, disposed: false, emotionWheelOpen: open, room: { phase: "open" },
    emotions: Array.from({ length: 8 }, (_, index) => ({ marker: String(index + 1) })),
    view: { comboOpen: false, focus() {}, element: { hidden: false, contains: (value: unknown) => value === target && target !== body } },
    toggleEmotionWheel() { sent.push("toggle"); }, sendEmotion(emotion: { marker: string }) { sent.push(emotion.marker); } };
  const event = { key: code.slice(-1), code, target, preventDefault() {}, stopPropagation() { stopped = true; }, ...changes };
  handleLobbyRoomKey(host as never, event, body);
  if (!stopped && focus !== "body") handleLobbyEmotionKey(host as never, event);
  return sent;
}

test("1-8 send an emotion once, open or closed, except while typing", () => {
  for (const open of [true, false]) for (const focus of ["body", "button"] as const) {
    assert.deepEqual(press("Digit1", focus, open), ["1"]);
    assert.deepEqual(press("Numpad8", focus, open), ["8"]);
  }
  assert.deepEqual(press("Digit1", "text", true), []);
  assert.deepEqual(press("Digit1", "body", true, { repeat: true }), []);
  assert.deepEqual(press("Digit9", "body", false), []);
  assert.deepEqual(press("Digit9", "body", true), ["toggle"]);
  assert.deepEqual(press("KeyA", "body", true), []);
});
