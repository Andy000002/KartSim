import { reportRaceError } from "./race-error-report";
import type { ClientControlHost } from "./client-control";

/** How long ICE may recover by itself before it is restarted. */
export const RESUME_DELAY_MS = 2_000;
/** Pause between attempts, and the longest one attempt may take. */
export const RESUME_RETRY_MS = 3_000;
export const RESUME_ATTEMPT_MS = 8_000;
/** Candidates are sent after this long even while gathering goes on. */
const GATHER_MS = 1_500;

export interface ResumeOptions {
  offerUrl: string;
  /** The node's secret for this connection; without it the path can only recover by itself. */
  session?: string;
  graceMs: number;
  fetchImpl: typeof fetch;
  fail(reason: string): void;
}

class SessionGoneError extends Error {}

const wait = (ms: number) => new Promise<void>(resolve => { setTimeout(resolve, ms); });

async function restartIce(peer: RTCPeerConnection, options: ResumeOptions): Promise<void> {
  const signal = AbortSignal.timeout(RESUME_ATTEMPT_MS);
  await peer.setLocalDescription(await peer.createOffer({ iceRestart: true }));
  const until = Date.now() + GATHER_MS;
  while (peer.iceGatheringState !== "complete" && Date.now() < until) await wait(50);
  const response = await options.fetchImpl(options.offerUrl, {
    method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ type: "offer", sdp: peer.localDescription?.sdp, session: options.session }),
    signal,
  });
  if (response.status === 410) throw new SessionGoneError("the server gave the seat away");
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  const answer = await response.json() as { type?: unknown; sdp?: unknown };
  if (answer?.type !== "answer" || typeof answer.sdp !== "string") throw new Error("Invalid answer");
  await peer.setRemoteDescription({ type: "answer", sdp: answer.sdp });
}

const resuming = new WeakSet<RTCPeerConnection>();

/**
 * Not in the release: a race connection whose path is lost is not ended. The
 * player drives on alone while ICE is restarted again and again on the same
 * connection (its data channels stay open, so commands sent meanwhile still
 * arrive); only after `graceMs`, or once the node has given the seat away,
 * does it fail. Call it on every connection state change.
 */
export function keepPathAlive(host: ClientControlHost, peer: RTCPeerConnection,
  options: ResumeOptions): void {
  const lost = () => host.peer === peer &&
    (peer.connectionState === "disconnected" || peer.connectionState === "failed");
  if (peer.connectionState === "connected") host.pathLost = false;
  if (!lost()) return;
  host.pathLost = true;
  if (resuming.has(peer)) return;
  resuming.add(peer);
  const lostAt = Date.now();
  let attempts = 0;
  let lastError = "";
  const over = () => Date.now() - lostAt >= options.graceMs;
  void (async () => {
    await wait(RESUME_DELAY_MS);
    // "connecting" is a restart under way: give it an attempt's time.
    while (host.peer === peer && peer.connectionState !== "connected" && !over()) {
      if (options.session) {
        attempts++;
        try {
          await restartIce(peer, options);
          const until = Date.now() + RESUME_ATTEMPT_MS;
          while (host.peer === peer && (peer.connectionState as string) !== "connected" &&
            Date.now() < until) await wait(100);
          if ((peer.connectionState as string) === "connected") break;
        } catch (error) {
          lastError = String(error);
          if (error instanceof SessionGoneError) break;
        }
      }
      await wait(RESUME_RETRY_MS);
    }
  })().finally(() => {
    resuming.delete(peer);
    if (host.peer !== peer) return;
    const ms = Date.now() - lostAt;
    if (peer.connectionState === "connected") {
      host.pathLost = false;
      reportRaceError("connection", `path recovered after ${ms} ms, ${attempts} attempts`);
      return;
    }
    options.fail(`path lost for ${ms} ms, ${attempts} attempts ${lastError}`.trim());
  });
}
