/**
 * Tracks whose multiplayer loading always fails: checkpoint (_S) scenarios and
 * village tracks with road events or weather the multiplayer race does not run
 * yet (track-admission-ledger.ts, load-track-map.ts). Found by loading every
 * track of the catalog; rooms do not list them, or the race ends for everyone.
 */
const unsupported = new Set([
  "abyss_S01", "beach_S01", "camelot_S01", "camelot_S03", "castle_S02", "facelift_desert_I10",
  "fengshen_S03", "fengshen_S04", "fengshen_S05", "fengshen_S07", "forest_S01", "forest_S02",
  "forest_S03", "gold_S01", "ice_S03", "jurassic_S01", "korea_S01", "mabi_S01", "maple_S01",
  "maple_S03", "mine_S01", "mine_S02", "mine_S03", "moonhill_R01_sn16", "nemo_S03",
  "olympos_S01", "olympos_S02", "olympos_S03", "pirate_R02_sn05", "pirate_S01", "steam_S01",
  "tomb_S01", "tomb_S02", "tomb_S03", "tomb_S04", "village_C108", "village_C114",
  "village_C116", "village_L01_02", "village_L01_04", "village_L02_01", "village_L02_03",
  "village_L03_01", "village_L03_02", "village_L03_03", "village_L03_03__id",
  "village_L03_03_short", "village_L03_04", "village_L03_05", "village_L03_05__id",
  "village_L03_06", "village_L03_07", "village_L04_01", "village_L04_03", "village_L04_05",
  "village_L04_06", "village_L04_07", "village_S01", "wkc_L01",
]);

export function multiplayerTrackSupported(trackId: string): boolean {
  return !unsupported.has(trackId);
}
