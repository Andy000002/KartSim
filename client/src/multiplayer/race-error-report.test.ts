import assert from "node:assert/strict";
import test from "node:test";
import { reportRaceError } from "./race-error-report";

test("the reason reaches the log and reporting never throws", () => {
  let url = "";
  reportRaceError("race", new Error("壞掉 & 100%"), value => { url = value; });
  const text = new URL(url, "http://x").searchParams.get("raceError")!;
  assert.ok(text.startsWith("race: Error: 壞掉 & 100% @ "), text);
  assert.ok(text.length <= 700);
  reportRaceError("race", "x", () => { throw new Error("offline"); });
  reportRaceError("race", "x", () => Promise.reject(new Error("offline")));
});
