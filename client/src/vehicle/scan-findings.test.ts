import assert from "node:assert/strict";
import test from "node:test";
import speedPools from "../../../server-go/internal/game/lobby/speed-random-tracks.json" with { type: "json" };
import { multiplayerTrackSupported } from "../resources/multiplayer-unsupported-tracks";
import { parseResourceXml } from "../resources/xml-utf16-parser";
import { KartAudioRuntime } from "./kart-audio-runtime";

test("a manifest with whitespace before its declaration still parses", () => {
  const text = "\t<?xml version='1.0' encoding='UTF-16'?><BodyParam a='1'/>";
  const bytes = new Uint8Array([255, 254, ...new Uint8Array(new Uint16Array([...text].map(c => c.charCodeAt(0))).buffer)]);
  assert.equal(parseResourceXml(bytes).root.name, "BodyParam");
});

test("an engine without exceed.ogg stays silent instead of ending the race", () => {
  const audio = Object.create(KartAudioRuntime.prototype);
  audio.setExceedActive(true);
  assert.equal(audio.exceedSource, undefined);
});

test("no random pool holds a track multiplayer cannot load", () => {
  for (const [code, ids] of Object.entries(speedPools))
    assert.deepEqual(ids.filter(id => !multiplayerTrackSupported(id)), [], code);
  assert.equal(multiplayerTrackSupported("facelift_desert_I10"), false);
});
