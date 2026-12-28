import assert from "node:assert/strict";
import test from "node:test";
import { keepPathAlive } from "./client-resume";
import { sendControlRequest, type ClientControlHost } from "./client-control";

// Not in the release: a lost path is restored on the same connection.

function setup(status: () => number) {
  const peer = {
    connectionState: "disconnected", iceGatheringState: "complete", localDescription: { sdp: "o" },
    offers: [] as unknown[],
    async createOffer(options: unknown) { this.offers.push(options); return { type: "offer", sdp: "o" }; },
    async setLocalDescription() {},
    async setRemoteDescription() { this.connectionState = "connected"; },
  };
  const host = { peer, pending: new Map(), nextId: 0 } as unknown as ClientControlHost;
  const bodies: Array<{ session?: string }> = [];
  const failed: string[] = [];
  const start = (session?: string) => keepPathAlive(host, peer as unknown as RTCPeerConnection, {
    offerUrl: "https://example.org/multiplayer/offer", session, graceMs: 300_000,
    fail: reason => { failed.push(reason); },
    fetchImpl: (async (_url: string, init: RequestInit) => {
      bodies.push(JSON.parse(String(init.body)));
      return new Response(JSON.stringify({ type: "answer", sdp: "a" }), { status: status() });
    }) as unknown as typeof fetch,
  });
  return { peer, host, bodies, failed, start };
}
const flush = async () => { for (let i = 0; i < 20; i++) await new Promise(resolve => setImmediate(resolve)); };

test("ICE restarts until the path is back", async t => {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"] });
  let online = false;
  const { peer, host, bodies, failed, start } = setup(() => online ? 200 : 502);
  start("secret");
  start("secret");
  assert.equal(host.pathLost, true);
  for (let i = 0; i < 40; i++) { t.mock.timers.tick(1_000); await flush(); }
  assert.ok(bodies.length > 5, String(bodies.length));
  online = true;
  for (let i = 0; i < 5; i++) { t.mock.timers.tick(1_000); await flush(); }
  assert.equal(peer.connectionState, "connected");
  assert.equal(host.pathLost, false);
  assert.deepEqual(failed, []);
  assert.deepEqual(peer.offers[0], { iceRestart: true });
  assert.equal(bodies[0]!.session, "secret");
});

test("a seat the node gave away ends it at once, silence after the grace", async t => {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"] });
  const gone = setup(() => 410);
  gone.start("secret");
  for (let i = 0; i < 4; i++) { t.mock.timers.tick(1_000); await flush(); }
  assert.equal(gone.failed.length, 1);
  const silent = setup(() => 502);
  silent.start("secret");
  for (let i = 0; i < 290; i++) { t.mock.timers.tick(1_000); await flush(); }
  assert.equal(silent.failed.length, 0);
  for (let i = 0; i < 20; i++) { t.mock.timers.tick(1_000); await flush(); }
  assert.equal(silent.failed.length, 1);
});

test("in an outage a finish waits, other requests are refused", async t => {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"], now: 1_000_000 });
  const sent: string[] = [];
  const host = { pending: new Map(), nextId: 0, pathLost: true,
    control: { readyState: "open", bufferedAmount: 0, send: (text: string) => { sent.push(text); }, close() {} },
  } as unknown as ClientControlHost;
  await assert.rejects(sendControlRequest(host, { type: "team-charge" }), /Connection busy/);
  let state = "waiting";
  const finish = sendControlRequest(host, { type: "finish", elapsedMs: 1 });
  finish.then(() => { state = "done"; }, () => { state = "failed"; });
  t.mock.timers.tick(100_000);
  await flush();
  assert.equal(state, "waiting");
  assert.equal(sent.length, 1);
  host.pending.get("1")!.resolve({ type: "room" });
  await flush();
  assert.equal(state, "done");
});
