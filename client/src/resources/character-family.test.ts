import assert from "node:assert/strict";
import test from "node:test";
import { readFileSync } from "node:fs";
import { CHARACTER_FAMILIES, characterFamily } from "./character-family";

test("characters group under their original rider", () => {
  const of = (internalId: string, title: string) => characterFamily({ internalId, title });
  assert.equal(of("bazzi_santa", "圣诞宝宝"), "bazzi");
  assert.equal(of("twoTopBazzi", "黑杰克假发宝宝"), "bazzi");
  assert.equal(of("heroDao", "皮蛋超人"), "other");
  assert.equal(of("run_dizini", "气喘呼呼的黑妞 Toons"), "other");
  assert.equal(of("dogUni", "狗狗小乖"), "other");
  assert.equal(of("neo_2014", "NEW尼欧"), "neo");
  assert.equal(of("brawlMos", "吵闹小强"), "collab");
  assert.equal(of("neoul", "奈尔"), "other");
  assert.equal(of("snowmanFairyKero", "雪人凯罗"), "kero");
  assert.equal(of("narin_donut", "侍应生奈琳"), "narin");
  assert.equal(of("bazzi_pinkbin", "品克缤宝宝"), "collab");
  assert.equal(of("slimeDao", "绿水灵皮蛋"), "collab");
  assert.equal(of("marid_noble", "贵族蓝蓝"), "other");
  assert.equal(of("neoul_Unicorn", "独角兽睡衣奈尔"), "other");
  assert.equal(of("xiyangyang", "羊羊皮蛋"), "collab");
  assert.equal(of("zhindaru", "阿哥"), "other");
  assert.equal(of("run_dao", "勇往直前的皮蛋 X test"), "test");
  assert.equal(of("daejuni", "daejuni (99)"), "test");
  assert.equal(of("run_cakepi", "run_cakepi"), "test");
});

test("every catalog character lands in exactly one listed tab", () => {
  const catalog = JSON.parse(readFileSync(new URL("../../../server-go/internal/data/economy/catalog.json", import.meta.url), "utf8"));
  const counts = new Map(CHARACTER_FAMILIES.map(({ id }) => [id, 0]));
  const characters = catalog.items.filter((item: any) => item.kind === "character");
  for (const item of characters) {
    const id = characterFamily(item);
    assert.ok(counts.has(id));
    counts.set(id, counts.get(id)! + 1);
  }
  assert.deepEqual(["collab", "kero", "narin"].map(id => counts.get(id)), [35, 3, 3]);
  assert.equal([...counts.values()].reduce((a, b) => a + b), characters.length);
});
