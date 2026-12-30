/**
 * Tracks whose multiplayer loading always fails, found by loading every track
 * of the catalog; rooms do not list them, or the race ends for everyone. The
 * checkpoint (_S) and weather tracks once listed here load since the merge of
 * upstream's 2026-12-30 main.
 */
const unsupported = new Set([
  "facelift_desert_I10",
]);

export function multiplayerTrackSupported(trackId: string): boolean {
  return !unsupported.has(trackId);
}
