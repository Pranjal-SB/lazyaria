import test from "node:test";
import assert from "node:assert/strict";
import { MISSES, applyBadge, badgeLook, nextState } from "../src/badge.js";

test("an empty badge shows nothing", () => {
  assert.deepEqual(badgeLook(undefined), { text: "", color: "#16a34a", title: "lazyaria" });
});
test("one catch shows 1", () => {
  assert.deepEqual(badgeLook(nextState(undefined, "caught")), { text: "1", color: "#16a34a", title: "lazyaria" });
});
test("the count stops at 99", () => {
  let state;
  for (let i = 0; i < 120; i++) state = nextState(state, "caught");
  assert.equal(badgeLook(state).text, "99");
});
test("a miss shows ! and wins over the count", () => {
  assert.deepEqual(badgeLook(nextState(nextState(undefined, "caught"), "missed")), { text: "!", color: "#d97706", title: "lazyaria: a download stayed in the browser. Click to see why." });
});
test("seen clears the badge", () => {
  assert.deepEqual(badgeLook(nextState(nextState(undefined, "missed"), "seen")), { text: "", color: "#16a34a", title: "lazyaria" });
});
test("nextState leaves its input alone", () => {
  const state = { caught: 2, missed: false };
  assert.notStrictEqual(nextState(state, "caught"), state);
  assert.deepEqual(nextState(state, "caught"), { caught: 3, missed: false });
  assert.deepEqual(nextState(state, "missed"), { caught: 2, missed: true });
  assert.deepEqual(state, { caught: 2, missed: false });
});
test("applyBadge sets both values from the look", async () => {
  const calls = [];
  const action = {
    setBadgeBackgroundColor: async (o) => calls.push(["bg", o]),
    setBadgeText: async (o) => calls.push(["text", o]),
    setTitle: async (o) => calls.push(["title", o]),
  };
  await applyBadge(action, { text: "3", color: "#123456", title: "t" });
  assert.deepEqual(calls, [["bg", { color: "#123456" }], ["text", { text: "3" }], ["title", { title: "t" }]]);
});
test("a download left because it was old is not a miss", () => {
  assert.equal(MISSES.has("old"), false);
  assert.deepEqual([...MISSES].sort(), ["error", "no-access", "post", "refused", "unseen"]);
});
