import assert from "node:assert/strict";
import test from "node:test";
import { connectGameClient, DISCONNECT_GRACE_MS, MAX_MISSED_PINGS, type ClientConnectionHost,
  type ServerControlEvent } from "./client-connect";

// Not in the release: how long a race connection survives a lost path.

class Peer extends EventTarget {
  connectionState = "new";
  iceGatheringState = "complete";
  localDescription: unknown = null;
  onconnectionstatechange: (() => void) | null = null;
  channels: Array<{ readyState: string; onopen?: () => void }> = [];
  createDataChannel() {
    const channel = { readyState: "connecting" };
    this.channels.push(channel);
    return channel;
  }
  async createOffer() { return { type: "offer", sdp: "offer" }; }
  async setLocalDescription(value: unknown) { this.localDescription = value; }
  async setRemoteDescription() {
    this.connectionState = "connected";
    for (const channel of this.channels) { channel.readyState = "open"; channel.onopen?.(); }
  }
  close() { this.connectionState = "closed"; }
  change(state: string) { this.connectionState = state; this.onconnectionstatechange?.(); }
}

async function connected() {
  const peer = new Peer();
  const state = { closed: 0, answering: true };
  const host = {
    request: async (message: { type: string }) => {
      if (!state.answering) throw new Error("Request timeout");
      return message.type === "hello" ? { type: "welcome", playerId: "p", capabilities: [] } : { type: "clock" };
    },
    dispose(this: ClientConnectionHost) {
      state.closed++;
      this.peer = undefined;
      clearInterval(this.heartbeat);
      clearTimeout(this.disconnectTimer);
    },
  } as unknown as ClientConnectionHost;
  await connectGameClient(host, "https://example.org/multiplayer/offer", "T", "p3553", {}, "", true, "t", {
    validateControlMessage: value => value as ServerControlEvent,
    peerFactory: () => peer as unknown as RTCPeerConnection,
    fetchImpl: (async () => new Response(JSON.stringify({ type: "answer", sdp: "a" }))) as typeof fetch,
    now: () => 1,
  });
  return { peer, state };
}
const settle = () => new Promise(resolve => setImmediate(resolve));

test("a path that comes back within the grace keeps the race", async t => {
  t.mock.timers.enable({ apis: ["setTimeout", "setInterval", "Date"] });
  const { peer, state } = await connected();
  const pass = async (ms: number) => {
    for (let at = 0; at < ms; at += 1_000) { t.mock.timers.tick(1_000); await settle(); }
  };
  peer.change("disconnected");
  await pass(DISCONNECT_GRACE_MS - 10_000);
  peer.change("connected");
  await pass(DISCONNECT_GRACE_MS);
  assert.equal(state.closed, 0);
  peer.change("disconnected");
  await pass(DISCONNECT_GRACE_MS + 10_000);
  assert.equal(state.closed, 1);
});

test("only consecutive unanswered pings end the race", async t => {
  t.mock.timers.enable({ apis: ["setTimeout", "setInterval"] });
  const { state } = await connected();
  const pings = async (count: number, answering: boolean) => {
    state.answering = answering;
    for (let index = 0; index < count; index++) { t.mock.timers.tick(10_000); await settle(); }
  };
  await pings(MAX_MISSED_PINGS - 1, false);
  await pings(1, true);
  await pings(MAX_MISSED_PINGS - 1, false);
  assert.equal(state.closed, 0);
  await pings(1, false);
  assert.equal(state.closed, 1);
});
