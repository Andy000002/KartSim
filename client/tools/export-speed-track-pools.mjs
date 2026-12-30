#!/usr/bin/env node
// Export the random-track pools of speed rooms (the client's
// timeAttackRandomTrackGroups) into
// server-go/internal/game/lobby/speed-track-pools.json, which the game node
// draws from. Usage, from client/:
//   node --import tsx tools/export-speed-track-pools.mjs
import { writeFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { timeAttackRandomTrackGroups } from "../src/resources/track-catalog.ts";
import { loadResourceLibrary } from "./economy-export/resource-library.mjs";

const projectRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
/** Random-track codes of speed rooms and the client card each one names. */
const CODES = { 3: "hot1", 4: "hot2", 5: "hot3", 6: "hot4", 7: "hot5", 0: "all", 8: "new", 9: "clubSpeed", 30: "reverse", 40: "speedAll" };

const { library } = await loadResourceLibrary(projectRoot);
const groups = (await timeAttackRandomTrackGroups(library)).filter(group => group.gameType === "speed");
console.log(groups.map(group => `${group.id} ${group.trackIds.length}`).join("\n"));
const pools = {};
for (const [code, type] of Object.entries(CODES)) {
  const group = groups.find(candidate => candidate.randomType === type);
  if (!group?.trackIds.length) throw new Error(`speed random code ${code} (${type}) has no track`);
  pools[code] = group.trackIds;
}
writeFileSync(path.join(projectRoot, "server-go/internal/game/lobby/speed-track-pools.json"),
  `{\n${Object.entries(pools).map(([code, ids]) => `  "${code}": ${JSON.stringify(ids)}`).join(",\n")}\n}\n`);
