import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { parseShopCatalog } from "./shop-catalog";
import { defaultOffer, displayOffer, permanentFirst, ShopIndex } from "./shop-model";

test("items sold for good offer nothing else; the rest start on their longest term", () => {
  const full = parseShopCatalog(JSON.parse(readFileSync(
    new URL("../../../server-go/internal/data/economy/catalog.json", import.meta.url), "utf8")));
  const index = new ShopIndex(permanentFirst(full));
  const context = { wallet: { coupon: 1e9, lucci: 1e9, koin: 1e9 }, ownership: { owned: false, permanent: false } } as never;
  assert.equal(index.entries.length, full.items.length);
  index.entries.forEach((entry, position) => {
    const sold = full.items[position]!.offers, permanent = sold.some(offer => offer.days === 0);
    assert.equal(entry.item.offers.every(offer => offer.days === 0), permanent, entry.key);
    if (!permanent) assert.deepEqual(entry.item.offers, sold, entry.key);
    const start = defaultOffer(entry, context, displayOffer(entry)!.currency, true);
    const same = entry.item.offers.filter(offer => offer.currency === start.currency);
    assert.equal(start.days, permanent ? 0 : Math.max(...same.map(offer => offer.days)), entry.key);
    assert.ok(sold.includes(start), "a purchase names an offer the server sells");
  });
});
