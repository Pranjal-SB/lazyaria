import test from "node:test";
import assert from "node:assert/strict";
import { recentRow, recentParts, neverFlags, stateLook, whyText } from "../src/rows.js";

const entry = (over = {}) => ({ token: "t".repeat(32), name: "f.iso", outcome: "started", ...over });

test("a running download shows its percent", () => {
  assert.equal(recentRow(entry(), { state: "active", done: 42, total: 100 }), "f.iso · downloading 42%");
});
test("a running download of unknown size has no percent", () => {
  assert.equal(recentRow(entry(), { state: "active", done: 42, total: 0 }), "f.iso · downloading");
});
test("a finished download says done", () => {
  assert.equal(recentRow(entry(), { state: "done", done: 100, total: 100 }), "f.iso · done");
});
test("a token the host does not know says it is no longer in lazyaria", () => {
  assert.equal(recentRow(entry(), undefined), "f.iso · no longer in lazyaria");
});
test("while the host does not answer, rows say so", () => {
  assert.equal(recentRow(entry(), undefined, false), "f.iso · lazyaria is not answering");
  assert.equal(recentRow(entry(), { state: "done" }, false), "f.iso · done (lazyaria is not answering)");
  assert.equal(stateLook("done (lazyaria is not answering)").cls, "done");
  assert.equal(stateLook("downloading 42% (lazyaria is not answering)").pct, 42);
});
test("a paused capture that waits for the user says so", () => {
  assert.equal(recentRow(entry({ outcome: "asked" }), { state: "paused", label: "waiting for you (from browser)" }), "f.iso · waiting for you");
  assert.equal(recentRow(entry(), { state: "paused", label: "paused" }), "f.iso · paused");
});
test("other states have words too", () => {
  assert.equal(recentRow(entry(), { state: "queued" }), "f.iso · queued");
  assert.equal(recentRow(entry(), { state: "error" }), "f.iso · failed");
  assert.equal(recentRow(entry(), { state: "retry-wait" }), "f.iso · retrying");
});
test("a capture with no token is described by its outcome", () => {
  assert.equal(recentRow(entry({ token: "", outcome: "refreshed" }), undefined), "f.iso · link refreshed");
  assert.equal(recentRow(entry({ token: "", outcome: "duplicate" }), undefined), "f.iso · already in lazyaria");
});

test("an undone capture says it was downloaded in the browser, whatever the host answers", () => {
  const e = entry({ outcome: "undone" });
  assert.equal(recentRow(e, undefined), "f.iso · downloaded in the browser");
  assert.equal(recentRow(e, { state: "removed" }), "f.iso · downloaded in the browser");
  assert.equal(recentRow(e, { state: "active", done: 1, total: 2 }), "f.iso · downloaded in the browser");
});
test("a removed job says it is no longer in lazyaria", () => {
  assert.equal(recentRow(entry({ outcome: "started" }), { state: "removed" }), "f.iso · no longer in lazyaria");
});

test("recentParts splits the name from the state, and recentRow joins them", () => {
  const e = entry();
  assert.deepEqual(recentParts(e, { state: "done" }), { name: "f.iso", state: "done" });
  assert.equal(recentRow(e, { state: "done" }), "f.iso · done");
});

test("a download left in the browser says why", () => {
  const e = entry({ name: "f", token: "", outcome: "left", why: "post" });
  assert.deepEqual(recentParts(e, undefined), { name: "f", state: "Stayed in the browser: it came from a form submit, which lazyaria cannot repeat" });
  assert.equal(recentRow(e, undefined), "f · Stayed in the browser: it came from a form submit, which lazyaria cannot repeat");
});
test("an unknown reason for a left download says unknown reason", () => {
  assert.equal(recentParts(entry({ token: "", outcome: "left", why: "nope" }), undefined).state, "Stayed in the browser: unknown reason");
});
test("every left reason has its words", () => {
  for (const why of ["old", "post", "error", "no-access", "refused", "unseen"]) assert.notEqual(whyText(why), "unknown reason", why);
  assert.equal(whyText("nope"), "unknown reason");
});

test("the never-capture button is offered once per host, on its newest row", () => {
  const rows = [{ host: "a.com" }, { host: "a.com" }, { host: "b.com" }, { host: "a.com" }, { host: "" }];
  assert.deepEqual(neverFlags(rows, []), [true, false, true, false, false]);
});
test("a host already on the never list gets no button", () => {
  const rows = [{ host: "a.com" }, { host: "b.com" }, { host: "a.com" }];
  assert.deepEqual(neverFlags(rows, ["a.com"]), [false, true, false]);
});

test("state words get a colour class and the percent for the piece bar", () => {
  assert.deepEqual(stateLook("downloading 62%"), { cls: "now", pct: 62 });
  assert.deepEqual(stateLook("downloading"), { cls: "now", pct: -1 });
  assert.deepEqual(stateLook("done"), { cls: "done", pct: -1 });
  assert.deepEqual(stateLook("waiting for you"), { cls: "wait", pct: -1 });
  assert.deepEqual(stateLook("failed"), { cls: "", pct: -1 });
});
