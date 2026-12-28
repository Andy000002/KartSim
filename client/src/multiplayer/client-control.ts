import { GameMotionDecoder, type DecodedGameMotion } from "./payload";
import { ClockSynchronizer, MotionRoundTripTracker } from "./network-timing";
import type { RaceScope, PodiumScope } from "./race-session";
import { forgetConnectedClient } from "./server-latency";

export interface ControlRequest {
  type: string;
  clientTick?: number;
  [key: string]: unknown;
}

interface PendingRequest {
  resolve(value: unknown): void;
  reject(reason: unknown): void;
  timer: ReturnType<typeof setTimeout>;
  clockTick?: number;
}

export interface ClientControlHost {
  peer?: Pick<RTCPeerConnection, "close">;
  control?: Pick<RTCDataChannel, "readyState" | "bufferedAmount" | "send" | "close">;
  motion?: Pick<RTCDataChannel, "close">;
  abort?: AbortController;
  heartbeat?: ReturnType<typeof setInterval>;
  iceRefresh?: ReturnType<typeof setInterval>;
  disconnectTimer?: ReturnType<typeof setTimeout>;
  /** Not in the release: the path to the server is lost and being restored. */
  pathLost?: boolean;
  /** When the server was last heard (Date.now()). */
  heardAt?: number;
  peerTransport?: { dispose(): void };
  decoder: GameMotionDecoder;
  cancelConnect?: (reason: Error) => void;
  nextId: number;
  pending: Map<string, PendingRequest>;
  clock: ClockSynchronizer;
  motionScope?: RaceScope;
  podiumScope?: PodiumScope;
  raceLatencies: Map<string, number>;
  playerId?: string;
  motionListeners: Set<(message: DecodedGameMotion) => void>;
  echoRtt: MotionRoundTripTracker;
  listeners: Set<(message: unknown) => void>;
  closeListeners: Set<() => void>;
}

/** Normalize any page URL to the same-origin SDP offer endpoint. */
export function sameOriginOfferUrl(pageUrl: string): string {
  const url = new URL(pageUrl);
  if (url.protocol !== "http:" && url.protocol !== "https:") {
    throw new Error("HTTP(S) page required");
  }
  url.pathname = "/multiplayer/offer";
  url.search = "";
  url.hash = "";
  return url.href;
}

/** Requests the race cannot do without: an outage delays them, it does not fail them. */
const ESSENTIAL_REQUESTS: ReadonlySet<string> = new Set(
  ["loaded", "load-failed", "finish", "return-room", "leave", "abort-race"]);
const REQUEST_TIMEOUT_MS = 10_000;
/** The longest an essential request waits for a lost path (DISCONNECT_GRACE_MS). */
const ESSENTIAL_WAIT_MS = 300_000;

/** Send a reliable control request with bounded queue, deadline and RTT tracking. */
export function sendControlRequest(host: ClientControlHost,
  message: ControlRequest): Promise<unknown> {
  const channel = host.control;
  if (!channel || channel.readyState !== "open") {
    return Promise.reject(new Error("Not connected"));
  }
  const essential = ESSENTIAL_REQUESTS.has(message.type);
  // What piles up in an outage would arrive as one burst (and count as
  // flooding), so only the essential requests are queued meanwhile.
  if (!essential && (host.pathLost || host.pending.size >= 32 || channel.bufferedAmount > 65_536)) {
    return Promise.reject(new Error("Connection busy"));
  }
  const id = String(++host.nextId);
  return new Promise((resolve, reject) => {
    const sentAt = Date.now();
    const expired = () => {
      const request = host.pending.get(id);
      if (essential && request && Date.now() - sentAt < ESSENTIAL_WAIT_MS &&
          (host.pathLost || (host.heardAt ?? 0) < sentAt)) {
        request.timer = setTimeout(expired, REQUEST_TIMEOUT_MS);
        return;
      }
      if (message.type === "clock") host.echoRtt.failed(id);
      host.pending.delete(id);
      reject(new Error("Request timeout; synchronize room before retrying"));
    };
    const timer = setTimeout(expired, REQUEST_TIMEOUT_MS);
    host.pending.set(id, {
      resolve, reject, timer,
      clockTick: message.type === "clock" ? message.clientTick : undefined,
    });
    if (message.type === "clock") host.echoRtt.begin(id, message.clientTick!);
    try { channel.send(JSON.stringify({ ...message, requestId: id })); }
    catch (error) {
      clearTimeout(timer);
      host.pending.delete(id);
      if (message.type === "clock") host.echoRtt.failed(id);
      reject(error);
    }
  });
}

export function subscribeControl(host: ClientControlHost,
  listener: (message: unknown) => void): () => void {
  host.listeners.add(listener);
  return () => { host.listeners.delete(listener); };
}

export function onClientClose(host: ClientControlHost, listener: () => void): () => void {
  host.closeListeners.add(listener);
  return () => { host.closeListeners.delete(listener); };
}

/** Release all transport state and reject requests tied to the retired peer. */
export function disposeClient(host: ClientControlHost): void {
  const peer = host.peer;
  host.peer = undefined;
  forgetConnectedClient(host);
  host.abort?.abort();
  host.abort = undefined;
  clearInterval(host.heartbeat);
  host.heartbeat = undefined;
  clearInterval(host.iceRefresh);
  host.iceRefresh = undefined;
  clearTimeout(host.disconnectTimer);
  host.disconnectTimer = undefined;
  host.pathLost = false;
  host.peerTransport?.dispose();
  host.peerTransport = undefined;
  host.decoder = new GameMotionDecoder();
  host.cancelConnect?.(new Error("Connection closed"));
  for (const request of host.pending.values()) {
    clearTimeout(request.timer);
    request.reject(new Error("Connection closed"));
  }
  host.pending.clear();
  host.clock.reset();
  host.motionScope = undefined;
  host.podiumScope = undefined;
  host.raceLatencies.clear();
  host.playerId = undefined;
  host.motionListeners.clear();
  host.echoRtt.clear();
  host.control?.close();
  host.motion?.close();
  host.control = undefined;
  host.motion = undefined;
  peer?.close();
  if (peer) for (const listener of host.closeListeners) listener();
  host.listeners.clear();
  host.closeListeners.clear();
}
