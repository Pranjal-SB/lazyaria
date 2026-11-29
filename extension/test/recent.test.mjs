import test from "node:test";
import assert from "node:assert/strict";
import { markUndone } from "../src/recent.js";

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
