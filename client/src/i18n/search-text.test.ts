import assert from "node:assert/strict";
import test from "node:test";
import { readFileSync } from "node:fs";
import { searchText } from "./search-text";
import { parseShopCatalog } from "../shop/shop-catalog";
import { defaultShopQuery, queryShop, ShopIndex } from "../shop/shop-model";
import { filteredGarageItems } from "../ui/garage-selection";

test("simplified and traditional queries match the same text", () => {
  for (const [traditional, simplified] of [["凱羅", "凯罗"], ["寶寶", "宝宝"], ["關羽", "关羽"], ["棉花糖", "棉花糖"], ["緞帶肥肥 R4", "缎带肥肥 R4"]])
    assert.equal(searchText(traditional!), searchText(simplified!));
  assert.equal(searchText("HT+ Z7"), "ht+ z7");
});

test("the shop finds the same items in either script", () => {
  const index = new ShopIndex(parseShopCatalog(JSON.parse(readFileSync(
    new URL("../../../server-go/internal/data/economy/catalog.json", import.meta.url), "utf8"))));
  const find = (search: string) => queryShop(index, { ...defaultShopQuery(), search }).map(entry => entry.item.name);
  assert.ok(find("凯罗").length >= 3);
  assert.deepEqual(find("凱羅"), find("凯罗"));
  assert.deepEqual(find("學生會長"), find("学生会长"));
  // Taiwan items carry traditional names.
  assert.ok(find("缎带肥肥").some(name => name.includes("緞帶肥肥")));
});

test("the item window searches in either script", () => {
  const item = { kind: "character", itemId: 1, title: "雪人凯罗" };
  const host = { searchQuery: "凱羅", options: {}, categoryItems: () => [item] } as any;
  assert.deepEqual(filteredGarageItems(host), [item]);
});

test("the shop lists pets and flying pets in their own tabs", () => {
  const index = new ShopIndex(parseShopCatalog(JSON.parse(readFileSync(
    new URL("../../../server-go/internal/data/economy/catalog.json", import.meta.url), "utf8"))));
  for (const [kind, count] of [["flyingPet", 126], ["pet", 203]] as const) {
    const list = index.list("character", kind);
    assert.equal(list.length, count);
    assert.ok(list.every(entry => entry.item.kind === kind));
  }
});
