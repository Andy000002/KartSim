import assert from "node:assert/strict";
import test from "node:test";
import { V1TachometerPresentation } from "./v1-tachometer-presentation";

const panel = (name: string, children: unknown[] = []) => ({ name: "Panel", id: name, children });

/** The dashboard's gauge layers while the exceed gauge is usable but not in use. */
function usableGaugeLayers(layers: string[]) {
  const ops = { attribute: (node: { id?: string }, key: string) => key === "name" ? node.id : undefined,
    makeGaugePulse: () => ({}), makeCharger: () => ({}), frameAlpha: () => 1,
    updateGaugePulse: (state: unknown) => ({ state, alpha: 1 }) };
  const owner = new V1TachometerPresentation({ type: "V1GenTacho", root: panel("dashboard", layers.map(name => panel(name))),
    play1SPanels: [], blinkButtons: [], featureBindings: { exceedFeatures: true } } as never, 1, ops as never);
  const { visibility } = owner.update({ frameTickMs: 1_000, wallClockMs: 1_000, sourceTickMs: 1_000, stateCode: 0,
    speed: { displaySpeed: 100, layerThreshold: 120 },
    gauges: { mainRatio: 0, instantRatio: 0.5, teamBooster: false, teamRatio: 0 },
    collision: { crash: false, charging: false, timerEnabled: false, collisionAnchorMs: 0, refillAnchorMs: 0, cooldownMs: 0 },
    exceed: { active: false, usable: true, full: false, usableThresholdRatio: 0.1 },
    charger: { capacity: 0, count: 0 } }) as { visibility: Record<string, boolean> };
  return layers.filter(name => visibility[name]);
}

test("a usable exceed gauge always has a layer up, also on Taiwan V1 dashboards without a usable one", () => {
  assert.deepEqual(usableGaugeLayers(["instAccelGauge", "instAccelGaugeUsable", "instAccelGaugeOn"]), ["instAccelGaugeUsable"]);
  assert.deepEqual(usableGaugeLayers(["instAccelGauge", "instAccelGaugeOn"]), ["instAccelGauge"]);
});
