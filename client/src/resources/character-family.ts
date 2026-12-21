/**
 * Which original rider a character item is a version of. The item table has
 * no such field; the internal ids carry it (bazzi_santa, heroDao, run_marid).
 */
export interface CharacterFamily { readonly id: string; readonly name: string }

const FAMILIES: readonly (CharacterFamily & { pattern: RegExp })[] = [
  { id: "bazzi", name: "宝宝", pattern: /bazzi|ranyangyang/i },
  { id: "dao", name: "皮蛋", pattern: /(^|_)dao(?![a-z])|Dao(?![a-z])|^xiyangyang/ },
  { id: "dizni", name: "黑妞", pattern: /dizi?ni|mayyangyang/i },
  { id: "wonwon", name: "雯雯", pattern: /wonwon/i },
  { id: "uni", name: "小乖", pattern: /(^|_)uni(?![a-z])|Uni(?![a-z])/ },
  { id: "tiera", name: "茜茜", pattern: /tiera/i },
  { id: "marid", name: "蓝蓝", pattern: /marid/i },
  { id: "kephi", name: "胖墩", pattern: /kephi/i },
  { id: "lodumani", name: "海盗船长", pattern: /lodumani/i },
  { id: "twoTop", name: "黑杰克", pattern: /twotop/i },
];

/** Tab order: the riders with the most versions, everyone else, then test and unnamed items. */
export const CHARACTER_FAMILIES: readonly CharacterFamily[] = [
  ...FAMILIES.map(({ id, name }) => ({ id, name })), { id: "other", name: "其他" }, { id: "test", name: "测试" },
];

export function characterFamily(item: { internalId?: string; title?: string; name?: string }): string {
  const name = item.title ?? item.name ?? "", internalId = item.internalId ?? "";
  if (/test|测试/i.test(name) || /\(\d+\)$/.test(name) || (internalId !== "" && name === internalId)) return "test";
  return FAMILIES.find(({ pattern }) => pattern.test(internalId))?.id ?? "other";
}
