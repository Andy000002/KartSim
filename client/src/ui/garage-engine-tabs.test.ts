import assert from "node:assert/strict";
import test from "node:test";
import { filteredGarageKarts, GARAGE_ENGINE_FILTER } from "./garage-catalog-navigation";
import { garageCategoryItems, garageEngineTabs, garageSubTabs } from "./garage-selection";

test("garage lists each engine generation in its own tab", () => {
  const karts = garageEngineTabs.map(({ grade }) =>
    ({ kind: "kart", itemId: grade, title: `kart ${grade}`, kartType: 2, engineGrade: grade }));
  const host = { category: "kart", subCategory: "whole", options: { catalog: { karts } } } as any;
  const deps = { blockedKartItem: () => false } as any;
  const values = garageSubTabs(host).map(tab => tab.value);
  assert.equal(garageCategoryItems(host, deps).length, 9);
  for (const { value, grade } of garageEngineTabs) {
    assert.ok(values.includes(value));
    host.subCategory = value;
    assert.deepEqual(garageCategoryItems(host, deps).map(item => item.itemId), [grade]);
  }
});

test("garage strip filters by engine generation and keeps the type filters", () => {
  const karts = garageEngineTabs.map(({ grade }) =>
    ({ kind: "kart", itemId: grade, title: `kart ${grade}`, kartType: grade % 2 + 1, engineGrade: grade }));
  const host = { pageMode: "parts", filter: 0, search: { value: "" }, options: { catalog: { karts } } } as any;
  const deps = { blockedKart: () => false, canCustomize: () => true, progressionLayout: () => "x" } as any;
  const ids = (filter: number) => { host.filter = filter; return filteredGarageKarts(host, deps).map(k => k.itemId); };
  assert.equal(ids(0).length, 9);
  assert.deepEqual(ids(1), [2, 4, 6, 8]);
  for (const { grade } of garageEngineTabs) assert.deepEqual(ids(GARAGE_ENGINE_FILTER + grade), [grade]);
});

test("speed and item karts are separate top tabs with the same generations", () => {
  const karts = [1, 2].flatMap(kartType => garageEngineTabs.map(({ grade }) =>
    ({ kind: "kart", itemId: kartType * 100 + grade, title: "k", kartType, engineGrade: grade })));
  const host = { category: "speedKart", subCategory: "whole", options: { catalog: { karts } } } as any;
  const deps = { blockedKartItem: () => false } as any;
  const ids = () => garageCategoryItems(host, deps).map(item => item.itemId);
  assert.ok(ids().length === 9 && ids().every(id => id > 200));
  host.subCategory = "engine3";
  assert.deepEqual(ids(), [203]);
  host.category = "itemKart";
  assert.deepEqual(ids(), [103]);
  assert.equal(garageSubTabs(host).length, 10);
});
