/**
 * Which original rider a character item is a version of. The item table has
 * no such field; the internal ids carry it (bazzi_santa, heroDao, run_marid).
 */
export interface CharacterFamily { readonly id: string; readonly name: string }

const FAMILIES: readonly (CharacterFamily & { pattern: RegExp })[] = [
  // The MapleStory crossover comes first: it includes a 宝宝 version.
  { id: "maple", name: "枫之谷", pattern: /pinkbin|^(tobenHero|slimeDao|yeti|orchid|lucid)$/ },
  { id: "bazzi", name: "宝宝", pattern: /bazzi|ranyangyang/i },
  { id: "tiera", name: "茜茜", pattern: /tiera/i },
  { id: "neo", name: "尼欧", pattern: /(^|_)neo(?![a-z])|Neo(?![a-z])|^neooptimus/ },
  { id: "kero", name: "凯罗", pattern: /kero/i },
  { id: "narin", name: "奈琳", pattern: /narin/i },
];

/** Tab order: the chosen riders, everyone else, then test and unnamed items. */
export const CHARACTER_FAMILIES: readonly CharacterFamily[] = [
  ...FAMILIES.filter(({ id }) => id !== "maple").map(({ id, name }) => ({ id, name })),
  { id: "maple", name: "枫之谷" }, { id: "other", name: "其他" }, { id: "test", name: "测试" },
];

export function characterFamily(item: { internalId?: string; title?: string; name?: string }): string {
  const name = item.title ?? item.name ?? "", internalId = item.internalId ?? "";
  if (/test|测试/i.test(name) || /\(\d+\)$/.test(name) || (internalId !== "" && name === internalId)) return "test";
  return FAMILIES.find(({ pattern }) => pattern.test(internalId))?.id ?? "other";
}
