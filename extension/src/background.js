import { PROTOCOL } from "./names.js";
import { createPostLog } from "./posted.js";
import { skipReason, inflightKey, mayRead } from "./capture.js";
import { handleItem } from "./follow.js";
import { resumeStranded } from "./recover.js";
import { addPending, startPending } from "./pending.js";
import { getCookies, slim, downloadOptions } from "./cookies.js";
import { captureMessage, nameHint } from "./request.js";
import { registerMenus, pageMessage, pageCanCapture } from "./menu.js";
import { feedback, leftFeedback, pageFeedback, pageSent } from "./messages.js";
import { sendHost } from "./host.js";
import { markUndone, remember } from "./recent.js";
import { MISSES, applyBadge, badgeLook, nextState } from "./badge.js";
import * as notify from "./notify.js";

const api = globalThis.browser ?? globalThis.chrome;
const isFirefox = typeof globalThis.browser !== "undefined" && typeof globalThis.browser.runtime.getBrowserInfo === "function";
const VERSION = api.runtime.getManifest().version;
const INFLIGHT_MS = 60_000;
const RECENT_MAX = 20;
const posts = createPostLog({ ttlMs: 60_000, max: 200 });

// Observe only: a download that follows a form submit stays in the browser (see skipReason).
// Top level, so the event wakes a sleeping worker. HEAD is no form submit.
api.webRequest.onBeforeRequest.addListener(
  (d) => { if (d.method !== "GET" && d.method !== "HEAD") posts.note(d.url, Date.now()); },
  { urls: ["<all_urls>"], types: ["main_frame", "sub_frame"] },
);

// Settings and the in-flight set are cached, so an event handler decides
// without awaiting; two events can then never both pass the same check.
let enabled = true;
let neverSites = new Set();
const inflight = new Map(); // url -> expiry (ms)
// Firefox only: mirrored to storage.session, so a download left paused by a killed event page is
// found again at startup. Chromium holds suggest() in the worker; nothing there survives a kill.

const ready = (async () => {
  const [local, session] = await Promise.all([
    api.storage.local.get({ enabled: true, neverSites: [] }),
    api.storage.session.get({ inflight: {} }),
  ]);
  enabled = local.enabled !== false;
  neverSites = new Set(local.neverSites);
  if (isFirefox) {
    await resumeStranded({ saved: session.inflight, search: (q) => api.downloads.search(q), resume: (id) => api.downloads.resume(id) }).catch(() => {});
  }
  await api.storage.session.remove("inflight").catch(() => {});
})();

api.storage.onChanged.addListener((ch, area) => {
  if (area !== "local") return;
  if (ch.enabled) enabled = ch.enabled.newValue !== false;
  if (ch.neverSites) neverSites = new Set(ch.neverSites.newValue || []);
});

function saveInflight() {
  if (!isFirefox) return Promise.resolve();
  return api.storage.session.set({ inflight: Object.fromEntries(inflight) }).catch(() => {});
}
function release(item) {
  inflight.delete(inflightKey(item));
  return saveInflight();
}

// claim returns null and marks the item in flight when it should be captured.
function claim(item) {
  const now = Date.now();
  for (const [u, t] of inflight) if (t < now) inflight.delete(u);
  const reason = skipReason(item, {
    now, selfId: api.runtime.id, enabled, checkAge: isFirefox, neverSites, inflight: new Set(inflight.keys()),
    posted: (u) => !!u && posts.has(u, now),
  });
  if (reason === null) {
    inflight.set(inflightKey(item), now + INFLIGHT_MS);
    saveInflight();
  }
  return reason;
}

// What a download the browser keeps looks like in the popup's recent list. No url, query or cookie.
const NOT_RECORDED = new Set(["disabled", "incognito", "site", "self", "scheme", "inflight"]);
async function left(item, why) {
  if (NOT_RECORDED.has(why) || item.incognito) return;
  try {
    const u = new URL(inflightKey(item));
    if (!u.hostname) return; // blob: and data: have no host
    if (MISSES.has(why)) badge("missed");
    let name = nameHint(item);
    if (!name) {
      const seg = u.pathname.slice(u.pathname.lastIndexOf("/") + 1);
      try { name = decodeURIComponent(seg); } catch { name = seg; }
    }
    await remember(api.storage.local, { token: "", name, host: u.hostname, outcome: "left", why, at: Date.now() }, RECENT_MAX);
    // report() already told the user about a refused capture; one notification per miss.
    if (MISSES.has(why) && why !== "refused") notify.show(leftFeedback(name, why), {}).catch(() => {});
  } catch {
    // never throws into a download handler
  }
}

// One chain for every count change, so two captures at once cannot lose a count.
let shown = badgeLook(undefined); // the look last applied, so a pulse restore cannot paint a stale colour
let badgeChain = Promise.resolve();
function badge(event) {
  const run = badgeChain.then(async () => {
    const { badge: state } = await api.storage.session.get("badge");
    const next = nextState(state, event);
    await api.storage.session.set({ badge: next });
    const look = badgeLook(next);
    shown = look;
    await applyBadge(api.action, look);
    if (event === "caught") pulse(api.action);
  });
  badgeChain = run.catch(() => {});
  return run.catch(() => {});
}

// Three white flashes tell the eye a count changed; a failure to flash changes nothing.
function pulse(action) {
  (async () => {
    for (let i = 0; i < 3; i++) {
      await action.setBadgeBackgroundColor({ color: "#ffffff" }).catch(() => {});
      await new Promise((ok) => setTimeout(ok, 200));
      await action.setBadgeBackgroundColor({ color: shown.color }).catch(() => {});
      if (i < 2) await new Promise((ok) => setTimeout(ok, 200));
    }
  })().catch(() => {});
}

// Chromium: a download the extension never resolved in onDeterminingFilename.
// shortcut: in memory only, a worker restart forgets pending ids; persist in storage.session if misses go unrecorded.
const unseen = new Set();
if (!isFirefox) {
  api.downloads.onCreated.addListener((item) => {
    if (item.byExtensionId === api.runtime.id || item.incognito || !enabled) return;
    unseen.add(item.id);
  });
  api.downloads.onChanged.addListener((delta) => {
    if (!delta.filename || !unseen.has(delta.id)) return;
    unseen.delete(delta.id);
    api.downloads.search({ id: delta.id })
      .then((items) => (items && items[0] ? left(items[0], "unseen") : undefined))
      .catch(() => {});
  });
}

// What the host did with a capture, for the popup and the notification.
async function report(item, reply, fb) {
  const url = inflightKey(item);
  const entry = {
    token: (reply.item && reply.item.token) || "",
    name: (reply.item && reply.item.name) || nameHint(item),
    host: new URL(url).hostname,
    outcome: fb.kind,
    at: Date.now(),
  };
  if (fb.fallback) return notify.show(fb, {});
  badge("caught");
  await remember(api.storage.local, entry, RECENT_MAX);
  const extra = { token: entry.token, url, name: nameHint(item), item: slim(item) };
  if (fb.kind === "asked") {
    await addPending(api.storage.session, entry);
    try {
      await api.action.openPopup(); // never windows.update: it would steal focus
      return;
    } catch {
      /* no focused window: say it with a notification */
    }
  }
  return notify.show(fb, extra);
}

// Sends one capture to the host and tells the user. Returns the feedback; fb.fallback means the host did not take it.
async function capture(item, again = false) {
  const msg = captureMessage(item, {
    cookies: await getCookies(item, (q) => api.cookies.getAll(q), isFirefox),
    userAgent: navigator.userAgent,
    browser: isFirefox ? "firefox" : "chromium",
    version: VERSION,
    again,
  });
  const reply = await sendHost(msg);
  const fb = feedback(reply, { buttonsSupported: !isFirefox });
  await report(item, reply, fb).catch(() => {});
  return fb;
}

async function removeFromBrowser(id) {
  await api.downloads.cancel(id).catch(() => {});
  if (isFirefox) await api.downloads.removeFile(id).catch(() => {}); // a paused Firefox download may have made a partial file
  await api.downloads.erase({ id }).catch(() => {});
}

// Both browsers: handleItem decides what a download event does (src/follow.js).
const running = new Map(); // url -> Promise<feedback|null> of the capture in progress
const shared = { runs: running, key: inflightKey, claim, release, capture };

// Chromium: onDeterminingFilename gives the real name. suggest() is held
// until lazyaria answers; on an error it is called, so the browser finishes
// the original request (POST bodies and one-time links survive).
api.downloads.onDeterminingFilename?.addListener((item, suggest) => {
  unseen.delete(item.id);
  let done = false;
  const pass = () => { if (!done) { done = true; suggest(); } };
  ready
    .then(() => handleItem(item, {
      ...shared,
      skip: (i, why) => { left(i, why); pass(); },
      fallback: (i, why) => { left(i, why); pass(); },
      accept: async () => {
        done = true; // the held download is cancelled, not suggested
        await removeFromBrowser(item.id);
      },
    }))
    .catch(pass);
  return true;
});

// Firefox: pause at once, cancel and erase when lazyaria accepts, resume on error.
if (isFirefox) {
  api.downloads.onCreated.addListener(async (item) => {
    await ready;
    await handleItem(item, {
      ...shared,
      hold: (i) => api.downloads.pause(i.id).catch(() => {}),
      allowed: (i) => mayRead(i, (q) => api.permissions.contains(q)),
      skip: async (i, why) => { left(i, why); },
      fallback: (i, why) => { left(i, why); return api.downloads.resume(i.id).catch(() => {}); },
      accept: (i) => removeFromBrowser(i.id),
    }).catch(() => api.downloads.resume(item.id).catch(() => {}));
  });
}

// The browser downloads it itself. It carries our extension id, so claim() skips it.
// Returns whether the browser took it.
async function downloadInBrowser(url, name, cookieStoreId) {
  try {
    await api.downloads.download(downloadOptions(url, name, cookieStoreId));
    return true;
  } catch {
    return api.downloads.download({ url, ...(cookieStoreId ? { cookieStoreId } : {}) }).then(() => true, () => false);
  }
}

notify.listen(async (action, x) => {
  const base = { protocol: PROTOCOL, version: VERSION };
  if (action === "start") {
    await startPending(api.storage.session, x.token, (token) => sendHost({ type: "start", ...base, token }));
  } else if (action === "undo") {
    const r = await sendHost({ type: "undo", ...base, token: x.token });
    if (r.ok || (r.error && r.error.code === "gone")) {
      if (await downloadInBrowser(x.url, x.name, x.item && x.item.cookieStoreId)) await markUndone(api.storage.local, x.token);
      else await notify.show({ title: "Could not send it to the browser", text: "Open the link again to download it.", buttons: [] }, {});
    } else await notify.show({ title: "Could not undo", text: r.error?.text || "lazyaria did not answer. The download is still in lazyaria.", buttons: [] }, {});
  } else if (action === "again") {
    const fb = await capture(x.item, true);
    if (fb.fallback) await downloadInBrowser(x.url, x.name, x.item && x.item.cookieStoreId);
  }
});

async function hello() {
  const reply = await sendHost({ type: "hello", protocol: PROTOCOL, version: VERSION });
  await api.storage.local.set({ hostState: { reply, at: Date.now() } });
}

// The context menu: send the page (or a plain http(s) media url) to the resolver.
// An answer the daemon took stays silent; a refusal toasts its message verbatim.
async function capturePage(url, tab) {
  if (!pageCanCapture(url)) return;
  const reply = await sendHost(await pageMessage({ url, cookieStoreId: tab && tab.cookieStoreId }, {
    getAll: (q) => api.cookies.getAll(q),
    isFirefox,
    version: VERSION,
  }));
  await notify.show(reply.ok ? pageSent : pageFeedback(reply), {});
}
registerMenus(api, capturePage);
api.runtime.onStartup.addListener(hello);
api.runtime.onInstalled.addListener(hello);
