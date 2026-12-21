import test from "node:test";
import assert from "node:assert/strict";
import { feedback, leftFeedback } from "../src/messages.js";
import { whyText } from "../src/rows.js";
import { versionNote, hostMissing } from "../src/version.js";

const ok = (outcome, name = "f.iso") => ({ ok: true, protocol: 1, version: "0.2.0", outcome, item: { name } });
const btn = { buttonsSupported: true };

test("started offers the browser instead", () => {
  const f = feedback(ok("started"), btn);
  assert.equal(f.kind, "started");
  assert.equal(f.title, "Sent to lazyaria");
  assert.equal(f.text, "f.iso");
  assert.deepEqual(f.buttons, [{ title: "Download in the browser instead", action: "undo" }]);
  assert.equal(f.fallback, false);
});
test("asked offers Start", () => {
  const f = feedback(ok("asked"), btn);
  assert.equal(f.title, "Waiting for you in lazyaria");
  assert.deepEqual(f.buttons, [{ title: "Start", action: "start" }]);
});
test("refreshed has no buttons", () => {
  const f = feedback(ok("refreshed"), btn);
  assert.equal(f.title, "Link refreshed");
  assert.deepEqual(f.buttons, []);
});
test("duplicate offers Download again", () => {
  const f = feedback(ok("duplicate"), btn);
  assert.equal(f.title, "Already in lazyaria");
  assert.deepEqual(f.buttons, [{ title: "Download again", action: "again" }]);
});
test("error reply falls back to the browser", () => {
  const f = feedback({ ok: false, error: { code: "daemon_unreachable", text: "lazyaria is not running. Run `laria doctor`." } }, btn);
  assert.equal(f.kind, "error");
  assert.equal(f.title, "lazyaria could not take this download");
  assert.equal(f.text, "lazyaria is not running. Run `laria doctor`. The browser downloads it instead.");
  assert.equal(f.fallback, true);
  assert.deepEqual(f.buttons, []);
});
test("a reply that makes no sense is an error too", () => {
  assert.equal(feedback({ ok: true }, btn).fallback, true);
  assert.equal(feedback(undefined, btn).fallback, true);
});
test("Firefox text says what a click does", () => {
  const f = feedback(ok("started"), { buttonsSupported: false });
  assert.deepEqual(f.buttons, []);
  assert.equal(f.text, "f.iso\nClick to download in the browser instead.");
  assert.equal(feedback(ok("asked"), { buttonsSupported: false }).text, "f.iso\nClick to start.");
  assert.equal(feedback(ok("duplicate"), { buttonsSupported: false }).text, "f.iso\nClick to download again.");
  assert.equal(feedback(ok("refreshed"), { buttonsSupported: false }).text, "f.iso");
});

test("leftFeedback names the file and why it stayed", () => {
  const f = leftFeedback("f.iso", "post");
  assert.equal(f.kind, "left");
  assert.equal(f.title, "Left in the browser");
  assert.equal(f.text, "f.iso\n" + whyText("post"));
  assert.deepEqual(f.buttons, []);
  assert.deepEqual(f.actions, []);
  assert.equal(f.fallback, false);
});
test("leftFeedback without a name gives just the reason", () => {
  assert.equal(leftFeedback("", "error").text, whyText("error"));
});

test("versionNote: same version is quiet", () => {
  assert.equal(versionNote("0.2.0", { ok: true, version: "0.2.0" }), "");
});
test("versionNote: an older extension says so with both versions", () => {
  const note = versionNote("0.1.9", { ok: true, version: "0.2.0" });
  assert.match(note, /^This extension is older than lazyaria \(0\.1\.9 vs 0\.2\.0\)\./);
});
test("versionNote: an older lazyaria says so with both versions", () => {
  const note = versionNote("0.3.0", { ok: true, version: "0.2.0" });
  assert.match(note, /^lazyaria is older than this extension \(0\.3\.0 vs 0\.2\.0\)\./);
});
test("hostMissing: only a host that could not start", () => {
  assert.equal(hostMissing({ ok: false, error: { code: "host_missing", text: "x" } }), true);
  assert.equal(hostMissing({ ok: false, error: { code: "protocol_mismatch" } }), false);
  assert.equal(hostMissing({ ok: true, version: "0.2.0" }), false);
  assert.equal(hostMissing(undefined), false);
});
test("versionNote: a protocol mismatch gives the host's text", () => {
  const r = { ok: false, error: { code: "protocol_mismatch", text: "lazyaria v0.3.0 needs a newer extension: restart your browser." } };
  assert.equal(versionNote("0.2.0", r), r.error.text);
});
test("versionNote: unknown versions are quiet", () => {
  assert.equal(versionNote("0.2.0", { ok: true, version: "dev" }), "");
  assert.equal(versionNote("0.2.0", undefined), "");
});
