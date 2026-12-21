import assert from "node:assert/strict";
import test from "node:test";
import { Noticer } from "./noticer";

const settle = () => new Promise(resolve => setTimeout(resolve, 20));

test("waiting rewards are claimed page by page without opening the bubble", async () => {
  let waiting = [1, 2, 3, 4, 5];
  const claims: number[][] = [];
  const api = {
    notices: async () => ({ rewardBox: waiting.length,
      notices: waiting.length ? [{ title: "奖励箱", message: "m", kind: "rewardBox" }] : [] }),
    rewardBox: async () => ({ entries: waiting.map(id => ({ id })), page: 2 }),
    claimRewardBox: async (ids: number[]) => { claims.push(ids); waiting = waiting.filter(id => !ids.includes(id)); },
  };
  const noticer = new Noticer({ api } as any);
  await settle();
  assert.deepEqual(claims, [[1, 2], [3, 4], [5]]);
  assert.equal(noticer.open, false);
  noticer.dispose();
});

test("a failed claim leaves the box alone and stays quiet", async () => {
  let calls = 0;
  const api = {
    notices: async () => ({ rewardBox: 1, notices: [{ title: "奖励箱", message: "m", kind: "rewardBox" }] }),
    rewardBox: async () => ({ entries: [{ id: 1 }], page: 2 }),
    claimRewardBox: async () => { calls++; throw new Error("offline"); },
  };
  const noticer = new Noticer({ api } as any);
  await settle();
  assert.equal(calls, 1);
  assert.equal(noticer.open, false);
  noticer.dispose();
});

test("quest reminders never open the bubble by themselves; admin notices still do", async () => {
  let shows = 0;
  const run = async (kind: string) => {
    shows = 0;
    const api = { notices: async () => ({ rewardBox: 0, notices: [{ title: "t", message: "m", kind }] }) };
    const noticer = new Noticer({ api } as any);
    (noticer as any).show = async () => { shows++; };
    await settle();
    noticer.dispose();
    return shows;
  };
  assert.equal(await run("quest"), 0);
  assert.equal(await run("notice"), 1);
});
