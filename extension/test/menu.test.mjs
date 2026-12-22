import test from "node:test";
import assert from "node:assert/strict";
import { menuUrl, registerMenus, MENU_ID } from "../src/menu.js";

const info = (over = {}) => ({ pageUrl: "https://site.example/watch/1", ...over });

test("a page context sends the page url", () => {
  assert.equal(menuUrl(info()), "https://site.example/watch/1");
});
test("a link context sends the link url", () => {
  assert.equal(menuUrl(info({ linkUrl: "https://cdn.example/a.mp4" })), "https://cdn.example/a.mp4");
});
test("a video's srcUrl is sent when it is plain http(s)", () => {
  assert.equal(menuUrl(info({ srcUrl: "https://cdn.example/v.mp4" })), "https://cdn.example/v.mp4");
  assert.equal(menuUrl(info({ srcUrl: "http://cdn.example/v.mp4" })), "http://cdn.example/v.mp4");
});
test("a video or audio srcUrl the daemon cannot fetch falls back to the page url", () => {
  for (const src of ["blob:https://site.example/9a", "mediastream:local", "data:video/mp4;base64,AA"]) {
    assert.equal(menuUrl(info({ srcUrl: src })), "https://site.example/watch/1");
  }
});
test("audio behaves like video", () => {
  assert.equal(menuUrl(info({ srcUrl: "https://cdn.example/a.mp3" })), "https://cdn.example/a.mp3");
  assert.equal(menuUrl(info({ srcUrl: "blob:https://site.example/9a" })), "https://site.example/watch/1");
});
test("no usable url yields an empty one the caller can reject", () => {
  assert.equal(menuUrl({}), "");
});

function fakeMenus() {
  const menus = { created: null, click: null };
  menus.create = (o) => { menus.created = o; };
  menus.onClicked = { addListener: (fn) => { menus.click = fn; } };
  return menus;
}
test("the menu is one entry for page, link, video and audio", () => {
  const menus = fakeMenus();
  registerMenus({ contextMenus: menus }, () => {});
  assert.equal(menus.created.id, MENU_ID);
  assert.equal(menus.created.title, "Send to lazyaria (video page)");
  assert.deepEqual(menus.created.contexts, ["page", "link", "video", "audio"]);
});
test("a click passes the menu's url to the handler", () => {
  const menus = fakeMenus();
  const seen = [];
  registerMenus({ contextMenus: menus }, (url) => seen.push(url));
  menus.click({ pageUrl: "https://site.example/w", linkUrl: "https://cdn.example/a" });
  assert.deepEqual(seen, ["https://cdn.example/a"]);
});
test("Firefox's menus namespace is used when contextMenus is absent", () => {
  const menus = fakeMenus();
  registerMenus({ menus }, () => {});
  assert.equal(menus.created.id, MENU_ID);
});
