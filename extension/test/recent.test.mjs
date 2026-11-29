import test from "node:test";
import assert from "node:assert/strict";
import { markUndone, remember } from "../src/recent.js";

function area(recent) {
  const data = { recent };
  return { data, get: async () => ({ recent: data.recent }), set: async (o) => Object.assign(data, o) };
}

test("markUndone changes only the entry with that token", async () => {
  const a = area([{ token: "a", outcome: "started" }, { token: "b", outcome: "started" }, { token: "", outcome: "duplicate" }]);
  await markUndone(a, "b");
  assert.deepEqual(a.data.recent.map((r) => r.outcome), ["started", "undone", "duplicate"]);
});
test("markUndone with no token or no match changes nothing", async () => {
  const a = area([{ token: "a", outcome: "started" }]);
  await markUndone(a, "");
  await markUndone(a, "zzz");
  assert.deepEqual(a.data.recent, [{ token: "a", outcome: "started" }]);
});
test("a row and a mark written at once are both kept", async () => {
  const data = { recent: [{ token: "a", outcome: "started" }] };
  const slow = {
    data,
    get: async () => { const r = data.recent; await new Promise((ok) => setTimeout(ok, 5)); return { recent: r }; },
    set: async (o) => Object.assign(data, o),
  };
  await Promise.all([remember(slow, { token: "b", outcome: "started" }, 20), markUndone(slow, "a"), remember(slow, { token: "c", outcome: "started" }, 2)]);
  assert.deepEqual(data.recent.map((r) => [r.token, r.outcome]), [["c", "started"], ["b", "started"]]);
  await markUndone(slow, "b");
  assert.equal(data.recent[1].outcome, "undone");
});
