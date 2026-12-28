import { tr } from "../i18n/locale";
import { showGameMessage } from "../ui/game-popups";
import { formatMultiplayerError } from "./errors";

/** What the host's Escape needs of the lobby controller. */
export interface HostAbortLobby {
  options: { status(message: string, error?: boolean): void };
  client: { request(message: Record<string, unknown>): Promise<unknown> };
  state: { room?: { roomId: string; hostId: string; phase: string; race?: { raceId: string } } };
  playerId: string;
}

export interface HostAbortDependencies {
  target?: Pick<EventTarget, "addEventListener" | "removeEventListener">;
  ask?(signal: AbortSignal): Promise<boolean>;
}

const ask = (signal: AbortSignal): Promise<boolean> => showGameMessage(tr("提示"),
  tr("确定要中断本局比赛吗？|所有玩家会一起返回房间，本局不计成绩。"),
  { yes: tr("中断比赛"), no: tr("继续比赛"), signal });

/**
 * Not in the release: Escape lets the room host call off the race while it
 * loads or runs (server command abort-race). The race's signal, aborted when
 * the race is released, removes the key and closes the question.
 */
export function bindHostAbort(host: HostAbortLobby, roomId: string, raceId: string,
  signal: AbortSignal, deps: HostAbortDependencies = {}): void {
  const target = deps.target ?? (typeof window === "undefined" ? undefined : window);
  if (!target || signal.aborted) return;
  let open = false;
  const current = () => {
    const room = host.state.room;
    return !signal.aborted && room?.roomId === roomId && room.race?.raceId === raceId &&
      room.hostId === host.playerId &&
      (room.phase === "loading" || room.phase === "countdown" || room.phase === "racing");
  };
  const onKeyDown = (event: Event) => {
    const key = event as KeyboardEvent;
    if (key.code !== "Escape" || key.repeat || open || !current()) return;
    key.preventDefault();
    open = true;
    // The question closes with the race, and when the race ends on its own
    // the answer no longer counts (current()).
    void (deps.ask ?? ask)(signal).then(async yes => {
      if (yes && current()) await host.client.request({ type: "abort-race", roomId, raceId });
    }).catch(error => {
      if (!signal.aborted)
        host.options.status(tr("中断比赛失败：{value}", { value: String(formatMultiplayerError(error)) }), true);
    }).finally(() => { open = false; });
  };
  target.addEventListener("keydown", onKeyDown);
  signal.addEventListener("abort", () => target.removeEventListener("keydown", onKeyDown), { once: true });
}
