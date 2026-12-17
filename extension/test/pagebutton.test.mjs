import test from "node:test";
import assert from "node:assert/strict";
import { pageCanCapture, pageMessage, pageCookies } from "../src/menu.js";
import { pageCaptureMessage } from "../src/request.js";
import { pageFeedback } from "../src/messages.js";

test("only plain http(s) pages can be captured", () => {
  assert.equal(pageCanCapture("https://site.example/w"), true);
  assert.equal(pageCanCapture("http://site.example/w"), true);
  for (const u of ["blob:https://site.example/9a", "about:blank", "chrome://extensions", "file:///tmp/x", "", undefined]) {
    assert.equal(pageCanCapture(u), false, u);
  }
});

const cookies = [{ name: "sid", value: "v", domain: "site.example", path: "/", secure: true, expirationDate: 1900000000 }];
const raw = [{ ...cookies[0], hostOnly: true, session: false, sameSite: "lax", storeId: "0", httpOnly: true }];
test("the capture.page payload carries the page as structured records", () => {
  assert.deepEqual(
    pageCaptureMessage("https://site.example/w", { cookies, userAgent: "UA", browser: "firefox", version: "0.4.0" }),
    {
      type: "capture",
      protocol: 1,
      version: "0.4.0",
      capture: { page: { url: "https://site.example/w", cookies, user_agent: "UA", browser: "firefox" } },
    },
  );
});

test("pageMessage collects the page's cookies and the user agent", async () => {
  const asked = [];
  Object.defineProperty(globalThis, "navigator", { value: { userAgent: "T/1" }, configurable: true });
  try {
    const msg = await pageMessage({ url: "https://site.example/w" }, {
      getAll: async (q) => { asked.push(q); return raw; },
      isFirefox: true,
      version: "0.4.0",
    });
    assert.deepEqual(asked, [{ domain: "site.example" }, ]);
    assert.equal(msg.capture.page.user_agent, "T/1");
    assert.equal(msg.capture.page.browser, "firefox");
    assert.deepEqual(msg.capture.page.cookies, [{ ...cookies[0], httpOnly: true }]);
  } finally {
    delete globalThis.navigator;
  }
});
test("pageMessage passes the tab's cookie store on Firefox", async () => {
  Object.defineProperty(globalThis, "navigator", { value: { userAgent: "T/1" }, configurable: true });
  try {
    const asked = [];
    await pageMessage({ url: "https://site.example/w", cookieStoreId: "s1" }, {
      getAll: async (q) => { asked.push(q); return []; },
      isFirefox: true, version: "0.4.0",
    });
    assert.deepEqual(asked, [{ domain: "site.example", storeId: "s1" }]);
  } finally {
    delete globalThis.navigator;
  }
});

test("the registrable domain is asked, an IP stays whole", async () => {
  const asked = [];
  const getAll = async (q) => { asked.push(q); return []; };
  await pageCookies({ url: "https://www.video.site.example/w" }, getAll, false);
  await pageCookies({ url: "http://127.0.0.1:8080/w" }, getAll, false);
  assert.deepEqual(asked, [{ domain: "site.example" }, { domain: "127.0.0.1" }]);
});

test("an answer the daemon took is silent", () => {
  assert.equal(pageFeedback({ ok: true, outcome: "started" }), null);
});
test("a refusal shows the daemon's message verbatim", () => {
  const fb = pageFeedback({ ok: false, error: { code: "bad", text: "this page needs the video module, planned for a later release" } });
  assert.equal(fb.text, "this page needs the video module, planned for a later release");
  assert.deepEqual(fb.buttons, []);
});
test("a host that did not answer says so", () => {
  const fb = pageFeedback({ ok: false, error: { code: "host_missing", text: "lazyaria is not connected" } });
  assert.equal(fb.text, "lazyaria is not connected");
});
test("an answer the extension cannot read says to update", () => {
  const fb = pageFeedback({});
  assert.match(fb.text, /Update lazyaria/);
});
