import assert from "node:assert/strict";
import test from "node:test";
import { installClientErrorLog } from "./client-error-log";

test("uncaught errors, rejections and lost contexts are reported once each", () => {
  const target = new EventTarget();
  const reports: string[] = [];
  installClientErrorLog(target, (stage, error) => { reports.push(`${stage}: ${String(error)}`); });
  const fire = (type: string, fields: object) => target.dispatchEvent(Object.assign(new Event(type), fields));
  fire("error", { error: new Error("a"), message: "a" });
  fire("error", { error: new Error("a"), message: "a" });
  fire("error", {});
  fire("unhandledrejection", { reason: new Error("b") });
  fire("unhandledrejection", { reason: new DOMException("gone", "AbortError") });
  fire("webglcontextlost", {});
  assert.deepEqual(reports.map(text => text.replace(/ heap=.*/, "")),
    ["page: Error: a", "promise: Error: b", "graphics: webglcontextlost"]);
  for (let index = 0; index < 100; index++) fire("error", { error: new Error(String(index)) });
  assert.equal(reports.length, 30);
});
