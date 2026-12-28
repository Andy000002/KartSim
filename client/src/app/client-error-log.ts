import { reportRaceError } from "../multiplayer/race-error-report";

/** Reports of one page load; a broken frame loop would otherwise send one per frame. */
const MAX_REPORTS = 30;

/** Heap use where the browser tells it (Chromium): a white page is often out of memory. */
function heap(): string {
  const memory = (performance as { memory?: { usedJSHeapSize: number; jsHeapSizeLimit: number } }).memory;
  return memory ? ` heap=${Math.round(memory.usedJSHeapSize / 1048576)}/${
    Math.round(memory.jsHeapSizeLimit / 1048576)}MB` : "";
}

/**
 * Not in the release: uncaught errors, rejected promises and lost graphics
 * contexts reach the server's access log (reportRaceError), each once.
 */
export function installClientErrorLog(target: EventTarget,
  report: (stage: string, error: unknown) => void = reportRaceError): void {
  const seen = new Set<string>();
  const once = (stage: string, error: unknown) => {
    const key = `${stage} ${String(error)}`;
    if (seen.has(key) || seen.size >= MAX_REPORTS) return;
    seen.add(key);
    report(stage, error);
  };
  target.addEventListener("error", event => {
    const { error, message } = event as ErrorEvent;
    // Resource errors (an <img> that did not load) carry neither.
    if (error || message) once("page", error ?? message);
  });
  target.addEventListener("unhandledrejection", event => {
    const reason = (event as PromiseRejectionEvent).reason as { name?: string } | undefined;
    if (reason?.name !== "AbortError") once("promise", reason);
  });
  // Neither event bubbles, so they are caught on the way down.
  for (const name of ["webglcontextlost", "webglcontextrestored"])
    target.addEventListener(name, () => { once("graphics", `${name}${heap()}`); }, true);
}
