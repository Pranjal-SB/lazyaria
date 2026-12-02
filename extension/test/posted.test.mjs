import test from "node:test";
import assert from "node:assert/strict";
import { createPostLog } from "../src/posted.js";

test("a noted url is found until the ttl passes", () => {
  const l = createPostLog({ ttlMs: 1000, max: 10 });
  l.note("https://a/x", 0);
  assert.equal(l.has("https://a/x", 999), true);
  assert.equal(l.has("https://a/x", 1001), false);
  assert.equal(l.has("https://a/y", 0), false);
});
test("the oldest entry goes when the log is full", () => {
  const l = createPostLog({ ttlMs: 1000, max: 2 });
  l.note("a", 0);
  l.note("b", 1);
  l.note("c", 2);
  assert.equal(l.has("a", 3), false);
  assert.equal(l.has("b", 3), true);
  assert.equal(l.has("c", 3), true);
});
test("noting a url again refreshes it", () => {
  const l = createPostLog({ ttlMs: 1000, max: 2 });
  l.note("a", 0);
  l.note("b", 1);
  l.note("a", 900);
  l.note("c", 901);
  assert.equal(l.has("a", 1500), true);
  assert.equal(l.has("b", 1500), false);
});
test("a #fragment does not matter", () => {
  const l = createPostLog({ ttlMs: 1000, max: 10 });
  l.note("https://a/x#top", 0);
  assert.equal(l.has("https://a/x", 1), true);
  assert.equal(l.has("https://a/x#other", 1), true);
});
