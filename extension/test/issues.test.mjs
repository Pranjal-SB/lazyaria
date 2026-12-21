import test from "node:test";
import assert from "node:assert/strict";
import { issueUrl } from "../src/issues.js";

test("the issue link prefills title and body with the versions and browser", () => {
  const u = new URL(issueUrl("https://github.com/o/r/issues", { browser: "chromium", userAgent: "UA/1", extension: "0.4.0", lazyaria: "0.4.0" }));
  assert.equal(u.origin + u.pathname, "https://github.com/o/r/issues/new");
  assert.equal(u.searchParams.get("title"), "Browser support: chromium");
  const body = u.searchParams.get("body");
  for (const s of ["Browser: chromium", "User agent: UA/1", "Extension: 0.4.0", "lazyaria: 0.4.0"]) assert.ok(body.includes(s), s);
});
test("an unknown lazyaria version is said plainly", () => {
  const u = new URL(issueUrl("https://x/issues", { browser: "firefox", userAgent: "U", extension: "0.4.0" }));
  assert.ok(u.searchParams.get("body").includes("lazyaria: not connected"));
});
