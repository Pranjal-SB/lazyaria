import test from "node:test";
import assert from "node:assert/strict";
import { handleItem } from "../src/follow.js";

// A rig of fake deps. claim() mimics background.js: first caller wins, later ones see "inflight".
function rig(over = {}) {
  const log = [];
  const claimed = new Set();
  const d = {
    log,
    runs: new Map(),
    key: (i) => i.url,
    claim: (i) => (claimed.has(i.url) ? "inflight" : (claimed.add(i.url), null)),
    release: async (i) => { claimed.delete(i.url); log.push(`release ${i.id}`); },
    hold: async (i) => { log.push(`hold ${i.id}`); },
    skip: async (i, why) => { log.push(`skip ${i.id} ${why}`); },
    capture: async (i) => { log.push(`capture ${i.id}`); await new Promise((r) => setTimeout(r, 10)); return { fallback: false }; },
    accept: async (i) => { log.push(`accept ${i.id}`); },
    fallback: async (i, why) => { log.push(`fallback ${i.id} ${why}`); },
    ...over,
  };
  return d;
}
const it = (id, url = "https://h/f") => ({ id, url });

test("the same url twice sends one capture and removes both items", async () => {
  const d = rig();
  await Promise.all([handleItem(it(1), d), handleItem(it(2), d)]);
  assert.equal(d.log.filter((l) => l.startsWith("capture")).length, 1);
  assert.ok(d.log.includes("accept 1") && d.log.includes("accept 2"));
  assert.equal(d.runs.size, 0);
});
test("when lazyaria did not take it, both items go back to the browser", async () => {
  const d = rig({ capture: async () => ({ fallback: true }) });
  await Promise.all([handleItem(it(1), d), handleItem(it(2), d)]);
  assert.ok(d.log.includes("fallback 1 refused") && d.log.includes("fallback 2 refused"));
  assert.ok(!d.log.some((l) => l.startsWith("accept")));
});
test("a thrown capture falls back for both, and releases", async () => {
  const d = rig({ capture: async () => { throw new Error("x"); } });
  await Promise.all([handleItem(it(1), d), handleItem(it(2), d)]);
  assert.ok(d.log.includes("fallback 1 error") && d.log.includes("fallback 2 error"));
  assert.ok(d.log.includes("release 1"));
});
test("inflight with no running capture is sent normally", async () => {
  const d = rig({ claim: () => "inflight" });
  await handleItem(it(2), d);
  assert.ok(d.log.includes("capture 2") && d.log.includes("accept 2"));
  assert.ok(!d.log.some((l) => l.startsWith("release")), "a follower never releases the claim");
});
test("a skipped item is left to the browser, not held or captured", async () => {
  const d = rig({ claim: () => "incognito" });
  await handleItem(it(1), d);
  assert.deepEqual(d.log, ["skip 1 incognito"]);
});
test("a form submit skip passes its reason", async () => {
  const d = rig({ claim: () => "post" });
  await handleItem(it(1), d);
  assert.deepEqual(d.log, ["skip 1 post"]);
});
test("different urls run side by side", async () => {
  const d = rig();
  await Promise.all([handleItem(it(1, "https://h/a"), d), handleItem(it(2, "https://h/b"), d)]);
  assert.equal(d.log.filter((l) => l.startsWith("capture")).length, 2);
});
test("a download the browser may not read is left to it", async () => {
  const d = rig({ allowed: async () => false });
  await handleItem(it(1), d);
  assert.ok(!d.log.some((l) => l.startsWith("capture")));
  assert.ok(d.log.includes("fallback 1 no-access") && d.log.includes("release 1"));
});
