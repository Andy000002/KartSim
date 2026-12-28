/**
 * Leaves the reason a race ended in this browser in the server's access log
 * (a healthz request whose query names it), so a player who drops out needs
 * no developer console. Own server only; never throws and never waits.
 */
export function reportRaceError(stage: string, error: unknown,
  send: (url: string) => unknown = url => fetch(url, { cache: "no-store", keepalive: true })): void {
  try {
    const text = error instanceof Error
      ? `${error.name}: ${error.message} @ ${(error.stack ?? "").split("\n").filter(line => /:\d+:\d+/.test(line))
        .slice(0, 5).map(line => line.trim().replace(/https?:\/\/[^/]+/g, "")).join(" < ")}`
      : String(error);
    void Promise.resolve(send(`/multiplayer/healthz?raceError=${
      encodeURIComponent(`${stage}: ${text}`.slice(0, 700))}`)).catch(() => {});
  } catch { /* Reporting must not add a failure. */ }
}
