import test from "node:test";
import assert from "node:assert/strict";
import { skipReason, inflightKey } from "../src/capture.js";

const now = Date.parse("2026-01-01T00:00:10Z");
const ctx = (over = {}) => ({
  now, selfId: "self-id", enabled: true, neverSites: new Set(), inflight: new Set(), checkAge: true, ...over,
});
const item = (over = {}) => ({
  url: "https://dl.example.com/f.iso", finalUrl: "https://dl.example.com/f.iso",
  startTime: "2026-01-01T00:00:09Z", incognito: false, ...over,
});

test("a fresh https item with no flags is null", () => {
  assert.equal(skipReason(item(), ctx()), null);
});
test("ftp and http are captured", () => {
  assert.equal(skipReason(item({ finalUrl: "ftp://h/f" }), ctx()), null);
  assert.equal(skipReason(item({ finalUrl: "http://h/f" }), ctx()), null);
});
test("schemes other than http, https and ftp are skipped", () => {
  for (const u of ["blob:https://x/1", "data:text/plain,hi", "file:///a", "not a url"]) {
    assert.equal(skipReason(item({ url: u, finalUrl: u }), ctx()), "scheme", u);
  }
});
test("the final url decides the scheme", () => {
  assert.equal(skipReason(item({ url: "https://a/x", finalUrl: "blob:https://a/1" }), ctx()), "scheme");
  assert.equal(skipReason(item({ url: "blob:https://a/1", finalUrl: undefined }), ctx()), "scheme");
});
test("an old download is skipped", () => {
  assert.equal(skipReason(item({ startTime: "2026-01-01T00:00:04Z" }), ctx()), "old");
  assert.equal(skipReason(item({ startTime: "2026-01-01T00:00:05.5Z" }), ctx()), null);
});
test("Chromium does not check age: the filename event fires after slow headers", () => {
  assert.equal(skipReason(item({ startTime: "2026-01-01T00:00:01Z" }), ctx({ checkAge: false })), null);
});
test("a never-capture host and its parent domains are skipped", () => {
  const c = ctx({ neverSites: new Set(["example.com"]) });
  assert.equal(skipReason(item(), c), "site");
  assert.equal(skipReason(item({ finalUrl: "https://example.com/f" }), c), "site");
  assert.equal(skipReason(item({ finalUrl: "https://notexample.com/f" }), c), null);
  assert.equal(skipReason(item({ finalUrl: "https://example.com.evil.io/f" }), c), null);
});
test("a download this extension started is skipped", () => {
  assert.equal(skipReason(item({ byExtensionId: "self-id" }), ctx()), "self");
  assert.equal(skipReason(item({ byExtensionId: "other" }), ctx()), null);
});
test("incognito is skipped", () => {
  assert.equal(skipReason(item({ incognito: true }), ctx()), "incognito");
});
test("capture switched off is skipped", () => {
  assert.equal(skipReason(item(), ctx({ enabled: false })), "disabled");
});
test("inflight dedupes a repeated event", () => {
  const c = ctx();
  assert.equal(skipReason(item(), c), null);
  c.inflight.add(inflightKey(item()));
  assert.equal(skipReason(item(), c), "inflight");
});

import { originPattern, mayRead } from "../src/capture.js";
test("originPattern is the origin of the final url", () => {
  assert.equal(originPattern(item({ finalUrl: "https://dl.example.com:8443/a/b?x=1" })), "https://dl.example.com:8443/*");
});
test("mayRead asks permissions.contains and says no on false or error", async () => {
  const asked = [];
  assert.equal(await mayRead(item(), async (q) => (asked.push(q), true)), true);
  assert.deepEqual(asked, [{ origins: ["https://dl.example.com/*"] }]);
  assert.equal(await mayRead(item(), async () => false), false);
  assert.equal(await mayRead(item(), async () => { throw new Error("x"); }), false);
});

test("a download from a form submit (non-GET) is skipped", () => {
  const posted = new Set(["https://dl.example.com/f.iso"]);
  assert.equal(skipReason(item(), ctx({ posted: (u) => posted.has(u) })), "post");
});
test("a redirect target that was posted is skipped too", () => {
  const posted = new Set(["https://dl.example.com/one-time"]);
  const it = item({ url: "https://dl.example.com/form", finalUrl: "https://dl.example.com/one-time" });
  assert.equal(skipReason(it, ctx({ posted: (u) => posted.has(u) })), "post");
});
test("without a posted predicate nothing is skipped as a post", () => {
  assert.equal(skipReason(item(), ctx()), null);
  assert.equal(skipReason(item(), ctx({ posted: () => false })), null);
});
test("a POST that redirects to a GET file is captured", () => {
  const it = { url: "https://a.test/bulk?u=x", finalUrl: "https://b.test/d/f.mkv", startTime: now };
  assert.equal(skipReason(it, ctx({ posted: (u) => u === "https://a.test/bulk?u=x" })), null);
});
test("a file served by a POST stays in the browser", () => {
  const it = { url: "https://a.test/bulk?u=x", finalUrl: "https://b.test/d/f.mkv", startTime: now };
  assert.equal(skipReason(it, ctx({ posted: (u) => u === "https://b.test/d/f.mkv" })), "post");
});
test("no finalUrl: the posted url stays in the browser", () => {
  const it = { url: "https://a.test/dl" };
  assert.equal(skipReason(it, ctx({ posted: (u) => u === "https://a.test/dl" })), "post");
});
test("post wins over inflight", () => {
  const u = "https://dl.example.com/f.iso";
  assert.equal(skipReason(item(), ctx({ posted: () => true, inflight: new Set([u]) })), "post");
});
