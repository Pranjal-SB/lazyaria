import test from "node:test";
import assert from "node:assert/strict";
import { cookieHeader, captureMessage, nameHint } from "../src/request.js";

test("cookieHeader orders longer paths first, then names", () => {
  const h = cookieHeader([
    { name: "b", value: "2", path: "/" },
    { name: "a", value: "1", path: "/" },
    { name: "z", value: "9", path: "/dl/x" },
  ]);
  assert.equal(h, "z=9; a=1; b=2");
});
test("cookieHeader keeps the first of a duplicate name", () => {
  const h = cookieHeader([
    { name: "sid", value: "root", path: "/" },
    { name: "sid", value: "deep", path: "/a/b" },
  ]);
  assert.equal(h, "sid=deep");
});
test("cookieHeader of nothing is empty", () => {
  assert.equal(cookieHeader([]), "");
});

const item = {
  url: "https://a/x", finalUrl: "https://dl.example.com/f.iso?sig=x", referrer: "https://example.com/",
  filename: "/home/u/Downloads/f.iso", totalBytes: 104857600,
};
test("captureMessage has the wire shape", () => {
  const m = captureMessage(item, {
    cookies: [{ name: "sid", value: "abc", path: "/" }], userAgent: "UA/1", browser: "chromium", version: "0.2.0",
  });
  assert.deepEqual(m, {
    type: "capture", protocol: 1, version: "0.2.0",
    capture: {
      url: "https://dl.example.com/f.iso?sig=x", referer: "https://example.com/", user_agent: "UA/1",
      cookie: "sid=abc", name_hint: "f.iso", size: 104857600, browser: "chromium", again: false,
    },
  });
});
test("captureMessage passes again through and falls back to url", () => {
  const m = captureMessage({ url: "https://a/x" }, { cookies: [], userAgent: "", browser: "firefox", version: "1", again: true });
  assert.equal(m.capture.again, true);
  assert.equal(m.capture.url, "https://a/x");
  assert.equal(m.capture.cookie, "");
  assert.equal(m.capture.name_hint, "");
});
test("captureMessage passes Firefox's size -1 through", () => {
  const m = captureMessage({ ...item, totalBytes: -1 }, { cookies: [], userAgent: "", browser: "firefox", version: "1" });
  assert.equal(m.capture.size, -1);
});
test("captureMessage drops a referrer that is not http or https", () => {
  const m = captureMessage({ ...item, referrer: "about:blank" }, { cookies: [], userAgent: "", browser: "chromium", version: "1" });
  assert.equal(m.capture.referer, "");
});
test("nameHint takes the basename with either separator", () => {
  assert.equal(nameHint({ filename: "/home/u/Downloads/f.iso" }), "f.iso");
  assert.equal(nameHint({ filename: "C:\\x\\f.iso" }), "f.iso");
  assert.equal(nameHint({ filename: "f.iso" }), "f.iso");
  assert.equal(nameHint({}), "");
  assert.equal(nameHint({ filename: "/a/b/" }), "");
});
