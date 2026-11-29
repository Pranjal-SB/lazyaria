import test from "node:test";
import assert from "node:assert/strict";
import { getCookies, firstParty } from "../src/cookies.js";

const item = (over = {}) => ({ url: "https://dl.a.example.com/f", finalUrl: "https://cdn.b.net/f", referrer: "https://www.example.com/page", cookieStoreId: "firefox-container-1", ...over });

test("Chromium: one query, with the store", async () => {
  const qs = [];
  await getCookies(item(), async (q) => (qs.push(q), []), false);
  assert.deepEqual(qs, [{ url: "https://cdn.b.net/f", storeId: "firefox-container-1" }]);
});
test("Firefox never asks for firstPartyDomain null", async () => {
  const qs = [];
  await getCookies(item(), async (q) => (qs.push(q), [{ name: "a" }]), true);
  assert.equal(qs.length, 1);
  assert.ok(!("firstPartyDomain" in qs[0]));
});
test("Firefox with first-party isolation: retry with the download's first party", async () => {
  const qs = [];
  const got = await getCookies(item(), async (q) => {
    qs.push(q);
    if (!("firstPartyDomain" in q)) throw new Error("firstPartyDomain is required");
    return [{ name: "a" }];
  }, true);
  assert.equal(qs[1].firstPartyDomain, "example.com");
  assert.equal(qs[1].storeId, "firefox-container-1");
  assert.deepEqual(got, [{ name: "a" }]);
});
test("all queries failing gives no cookies", async () => {
  assert.deepEqual(await getCookies(item(), async () => { throw new Error("x"); }, true), []);
});
test("firstParty uses the referrer, else the url", () => {
  assert.equal(firstParty(item()), "example.com");
  assert.equal(firstParty(item({ referrer: "" })), "b.net");
});

import { slim, downloadOptions } from "../src/cookies.js";
test("slim keeps the container, and the download goes back into it", () => {
  const s = slim(item({ secret: "x" }));
  assert.equal(s.cookieStoreId, "firefox-container-1");
  assert.ok(!("secret" in s));
  assert.deepEqual(downloadOptions("https://h/f", "f.bin", "firefox-container-1"),
    { url: "https://h/f", filename: "f.bin", conflictAction: "uniquify", cookieStoreId: "firefox-container-1" });
  assert.deepEqual(downloadOptions("https://h/f", "", undefined), { url: "https://h/f", conflictAction: "uniquify" });
});
