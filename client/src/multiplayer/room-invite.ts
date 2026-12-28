/**
 * 邀请游戏 (not served by the release's web service): an invitation is a
 * friend chat line that ends in a compact room tag. The friend's page asks
 * whether to join; a page outside the lobby joins once its lobby connects.
 */
import { tr } from "../i18n/locale";
import { showGameMessage } from "../ui/game-popups";

export interface RoomInvite { roomId: string; locked: boolean }

/** The connected lobby controller, as far as invitations use it. */
export interface InviteLobby {
  readonly disposed: boolean;
  readonly connected: boolean;
  readonly busy: boolean;
  readonly state: { room?: { roomId: string; locked?: boolean } };
  join(room: { roomId: string; locked: boolean; count: number; capacity: number }): Promise<unknown>;
}

type Ask = (title: string, message: string, options: { yes: string; no: string }) => Promise<boolean>;

const PREFIX = "邀請你來玩";
const TAG = /(?:\[([\w-]{22})\]|\{([\w-]{22})\})$/;
/** An accepted invitation waits this long for the player to open the lobby. */
const PENDING_MS = 5 * 60_000;

let lobby: InviteLobby | undefined;
let pending: { invite: RoomInvite; until: number } | undefined;
let asking = false;

/** The room as a chat line (at most 30 characters, so the UUID is packed): {…} is a locked room. */
export function encodeInvite(roomId: string, locked: boolean): string | undefined {
  const hex = roomId.replaceAll("-", "").toLowerCase();
  if (!/^[0-9a-f]{32}$/.test(hex)) return undefined;
  const bytes = hex.match(/../g)!.map(pair => String.fromCharCode(Number.parseInt(pair, 16))).join("");
  const id = btoa(bytes).replaceAll("+", "-").replaceAll("/", "_").replace(/=+$/, "");
  return PREFIX + (locked ? `{${id}}` : `[${id}]`);
}

export function parseInvite(text: string): RoomInvite | undefined {
  if (!text.startsWith(PREFIX)) return undefined;
  const match = TAG.exec(text.slice(PREFIX.length));
  if (!match || match[0].length !== text.length - PREFIX.length) return undefined;
  const hex = [...atob((match[1] ?? match[2])!.replaceAll("-", "+").replaceAll("_", "/"))]
    .map(char => char.charCodeAt(0).toString(16).padStart(2, "0")).join("");
  return { roomId: hex.replace(/^(.{8})(.{4})(.{4})(.{4})(.{12})$/, "$1-$2-$3-$4-$5"),
    locked: match[2] !== undefined };
}

/** The chat log shows an invitation without its tag. */
export function inviteDisplayText(text: string): string {
  return parseInvite(text) ? tr("邀请你加入房间") : text;
}

const live = () => lobby && !lobby.disposed && lobby.connected ? lobby : undefined;

/** The line that invites to the room this player is in. */
export function currentInviteText(): string | undefined {
  const room = live()?.state.room;
  return room && encodeInvite(room.roomId, room.locked === true);
}

/** join() does nothing while another command runs (the list refresh), so wait for it. */
async function joinInvited(target: InviteLobby, invite: RoomInvite): Promise<void> {
  for (let tries = 0; target.busy && tries < 25; tries++) await new Promise(resolve => setTimeout(resolve, 200));
  if (live() === target && !target.state.room) await target.join({ ...invite, count: 0, capacity: 8 });
}

/** A lobby connected: it receives invitations, and joins one accepted before. */
export function setInviteLobby(next: InviteLobby, now = Date.now()): void {
  lobby = next;
  const accepted = pending;
  pending = undefined;
  if (accepted && accepted.until > now) void joinInvited(next, accepted.invite);
}

/** A friend's live chat line; asks when it is an invitation this player can take. */
export function receiveInvite(message: { text: string }, nickname: string,
  ask: Ask = showGameMessage, now: () => number = Date.now): void {
  const invite = parseInvite(message.text);
  // In a room (or racing) the line stays in the chat log only.
  if (!invite || !nickname || asking || live()?.state.room) return;
  asking = true;
  const inLobby = live() !== undefined;
  void ask(tr("房间邀请"), inLobby
    ? tr("{value} 邀请你加入房间，|要现在加入吗？", { value: nickname })
    : tr("{value} 邀请你加入房间。|接受后请进入多人游戏，将自动加入。", { value: nickname }),
  { yes: tr("接受"), no: tr("拒绝") }).then(async yes => {
    if (!yes) return;
    const target = live();
    if (!target) pending = { invite, until: now() + PENDING_MS };
    else await joinInvited(target, invite);
  }).catch(error => console.warn("房间邀请处理失败", error)).finally(() => { asking = false; });
}
