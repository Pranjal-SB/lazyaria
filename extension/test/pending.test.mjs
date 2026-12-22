import test from "node:test";
import assert from "node:assert/strict";
import { addPending, removePending, firstPending, startPending } from "../src/pending.js";

const area = () => {
  const m = {};
  return { get: async (k) => ({ [k]: m[k] }), set: async (o) => Object.assign(m, o), remove: async (k) => { delete m[k]; }, m };
};

test("a second asked keeps the first, keyed by token", async () => {
  const s = area();
  await addPending(s, { token: "a", name: "one" });
  await addPending(s, { token: "b", name: "two" });
  assert.deepEqual(Object.keys(s.m.pending), ["a", "b"]);
  assert.equal(firstPending(s.m.pending).name, "one");
});
test("adding the same token again does not overwrite it", async () => {
  const s = area();
  await addPending(s, { token: "a", name: "one" });
  await addPending(s, { token: "a", name: "changed" });
  assert.equal(s.m.pending.a.name, "one");
});
test("removing one token leaves the others; the last removal clears the key", async () => {
  const s = area();
  await addPending(s, { token: "a", name: "one" });
  await addPending(s, { token: "b", name: "two" });
  await removePending(s, "a");
  assert.deepEqual(Object.keys(s.m.pending), ["b"]);
  await removePending(s, "b");
  assert.ok(!("pending" in s.m));
});
test("firstPending of nothing is undefined", () => {
  assert.equal(firstPending(undefined), undefined);
  assert.equal(firstPending({}), undefined);
});
test("Start from the popup keeps the card and returns the error text when the host answers an error", async () => {
  const s = area();
  await addPending(s, { token: "a", name: "one" });
  const bad = await startPending(s, "a", async () => ({ ok: false, error: { text: "gone" } }));
  assert.equal(bad, "gone Open lazyaria and start it there.");
  assert.ok(s.m.pending.a);
  const good = await startPending(s, "a", async () => ({ ok: true }));
  assert.equal(good, "");
  assert.ok(!("pending" in s.m));
});
