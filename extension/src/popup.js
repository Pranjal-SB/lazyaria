import { DOCS_URL, ISSUES_URL, PROTOCOL } from "./names.js";
import { issueUrl } from "./issues.js";
import { sendHost, makePortClient } from "./host.js";
import { createPoller, isLive, diffRows } from "./poll.js";
import { recentParts, neverFlags, stateLook } from "./rows.js";
import { versionNote, hostMissing } from "./version.js";
import { firstPending, removePending, startPending } from "./pending.js";
import { pageMessage, pageCanCapture } from "./menu.js";
import { pageFeedback, pageSent } from "./messages.js";
import { applyBadge, badgeLook, nextState } from "./badge.js";

const api = globalThis.browser ?? globalThis.chrome;
const VERSION = api.runtime.getManifest().version;
const $ = (id) => document.getElementById(id);
$("docs").href = DOCS_URL;
const isFirefox = typeof globalThis.browser !== "undefined" && typeof globalThis.browser.runtime.getBrowserInfo === "function";

// What the host said when the popup opened; null until it answers.
let hostReply = null;
function setIssueLinks() {
  const href = issueUrl(ISSUES_URL, {
    browser: isFirefox ? "firefox" : "chromium",
    userAgent: navigator.userAgent,
    extension: VERSION,
    lazyaria: hostReply && hostReply.ok ? hostReply.version : "",
  });
  $("issues").href = href;
  $("offline-issues").href = href;
}
setIssueLinks();

// Opening the popup is seeing the captures: clear the toolbar count it covers.
const seen = nextState(undefined, "seen");
api.storage.session.set({ badge: seen }).catch(() => {});
applyBadge(api.action, badgeLook(seen)).catch(() => {});

const neverDone = new Set(); // hosts added from this popup, offered an Undo

async function addNeverSite(host) {
  neverDone.add(host);
  const { neverSites = [] } = await api.storage.local.get("neverSites");
  if (!neverSites.includes(host)) await api.storage.local.set({ neverSites: [...neverSites, host] });
  await render();
}

async function undoNeverSite(host) {
  neverDone.delete(host);
  const { neverSites = [] } = await api.storage.local.get("neverSites");
  await api.storage.local.set({ neverSites: neverSites.filter((h) => h !== host) });
  await render();
}

// One host port for the whole time the popup is open; the poller asks on it one call at a time.
const hostPort = makePortClient((name) => api.runtime.connectNative(name));
let answering = true; // false while the host does not reply to the poll
let statusItems = new Map(); // token -> the host's status
let shown = []; // the rows on screen: {key, text, never}
let lis = []; // their <li>, same order

const poller = createPoller({
  request: async () => {
    const { recent = [] } = await api.storage.local.get("recent");
    const tokens = recent.filter((r) => r.outcome !== "undone").map((r) => r.token).filter(Boolean);
    if (!tokens.length) return { ok: true, items: [] };
    return hostPort.send({ type: "status", protocol: PROTOCOL, version: VERSION, tokens });
  },
  apply: (r) => {
    answering = !!r.ok;
    if (r.ok) statusItems = new Map((r.items || []).map((i) => [i.token, i]));
    render({ poll: false });
  },
  live: isLive,
});

const CELLS = 32;
// The state word and, while downloading with a known percent, the piece bar under the name.
function paintState(li, text) {
  const st = li.querySelector(".state");
  const look = stateLook(text);
  st.textContent = text;
  st.title = text;
  st.className = ("state " + look.cls).trim();
  let bar = li.querySelector(".bar");
  if (look.pct < 0) return bar && bar.remove();
  if (!bar) {
    bar = document.createElement("div");
    bar.className = "bar";
    bar.setAttribute("aria-hidden", "true");
    for (let i = 0; i < CELLS; i++) bar.append(document.createElement("i"));
    li.querySelector(".line").after(bar);
  }
  const done = Math.floor((CELLS * look.pct) / 100);
  [...bar.children].forEach((c, i) => { c.className = i < done ? "d" : i < done + 2 ? "n" : "p"; });
}

function makeRow(entry, state) {
  const li = document.createElement("li");
  const line = document.createElement("div");
  line.className = "line";
  const name = document.createElement("span");
  name.className = "name";
  name.textContent = entry.name;
  name.title = entry.name; // the full name when the line is cut
  const st = document.createElement("span");
  st.className = "state";
  line.append(name, st);
  li.append(line);
  paintState(li, state);
  if (entry.undo) {
    const msg = document.createElement("span");
    msg.className = "never-done";
    msg.textContent = "Never capturing from " + entry.host + ". ";
    const u = document.createElement("button");
    u.type = "button";
    u.className = "never";
    u.textContent = "Undo";
    u.addEventListener("click", () => undoNeverSite(entry.host));
    li.append(msg, u);
  }
  if (entry.never) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "never";
    b.textContent = "Never capture from " + entry.host;
    b.title = b.textContent;
    b.setAttribute("aria-label", b.textContent);
    b.addEventListener("click", () => addNeverSite(entry.host));
    li.append(b);
  }
  return li;
}

async function render({ poll = true } = {}) {
  const local = await api.storage.local.get({ enabled: true, recent: [], neverSites: [], hostState: null });
  const pending = firstPending((await api.storage.session.get("pending")).pending);

  $("enabled").checked = local.enabled !== false;
  $("enabled-word").textContent = local.enabled !== false ? "Capture on" : "Capture off";
  document.querySelector(".wm").classList.toggle("off", local.enabled === false);
  $("recent").classList.toggle("off", local.enabled === false);

  const offline = hostMissing(hostReply);
  $("offline").hidden = !offline;
  const note = versionNote(VERSION, hostReply || (local.hostState && local.hostState.reply));
  $("note").hidden = !note;
  $("note").textContent = note;

  $("pending").hidden = !pending;
  if (!pending) $("pending-error").hidden = true;
  if (pending) $("pending-name").textContent = pending.name;

  const flags = neverFlags(local.recent, local.neverSites);
  const undoSeen = new Set();
  const entries = local.recent.map((e, i) => {
    const undo = neverDone.has(e.host) && local.neverSites.includes(e.host) && !undoSeen.has(e.host);
    if (e.host) undoSeen.add(e.host);
    return { ...e, key: e.token || String(e.at), never: flags[i], undo };
  });
  const next = entries.map((e) => ({ key: e.key, never: e.never, undo: e.undo, text: recentParts(e, statusItems.get(e.token), answering).state }));
  const d = diffRows(shown, next);
  const list = $("recent");
  if (d.rebuild) {
    lis = entries.map((e, i) => makeRow(e, next[i].text));
    list.replaceChildren(...lis);
  } else {
    for (const u of d.updates) paintState(lis[u.index], u.text); // in place: focus stays
  }
  shown = next;
  $("empty").hidden = local.recent.length > 0;
  $("empty").textContent = offline
    ? "Nothing yet. Downloads you start in this browser show up here once lazyaria is connected."
    : "Nothing yet. Downloads you click in this browser show up here.";
  if (poll) poller.kick();
}

$("enabled").addEventListener("change", async (e) => {
  await api.storage.local.set({ enabled: e.target.checked });
  await render();
});
$("start").addEventListener("click", async () => {
  const pending = firstPending((await api.storage.session.get("pending")).pending);
  if (pending) {
    const err = await startPending(api.storage.session, pending.token, (token) => sendHost({ type: "start", protocol: PROTOCOL, version: VERSION, token }));
    $("pending-error").textContent = err;
    $("pending-error").hidden = !err;
  }
  await render();
});
$("notnow").addEventListener("click", async () => {
  const pending = firstPending((await api.storage.session.get("pending")).pending);
  if (pending) await removePending(api.storage.session, pending.token);
  $("later").hidden = !pending;
  await render();
});

// "Download this page's video": the active tab's url goes to the resolver, with the
// button off for tabs lazyaria cannot fetch (anything but http(s)).
async function activeTab() {
  const [tab] = await api.tabs.query({ active: true, currentWindow: true });
  return tab || {};
}
async function showTab() {
  $("page").hidden = !(pageCanCapture((await activeTab()).url));
}
$("page").addEventListener("click", async () => {
  const button = $("page");
  if (button.disabled) return;
  const label = button.textContent;
  button.disabled = true;
  button.textContent = "Sending...";
  $("page-status").hidden = true;
  const reply = await sendHost(await pageMessage(await activeTab(), {
    getAll: (q) => api.cookies.getAll(q),
    isFirefox,
    version: VERSION,
  }));
  const text = reply.ok ? pageSent.text : pageFeedback(reply).text;
  $("page-status").textContent = reply.ok ? pageSent.title + ". " + pageSent.text : text;
  $("page-status").hidden = false;
  setTimeout(() => { button.textContent = label; button.disabled = false; }, 2000);
});
showTab();

// Firefox grants host access on demand; the request needs this click's gesture.
api.permissions.contains({ origins: ["<all_urls>"] }).then((ok) => {
  $("perm").hidden = ok;
});
// Firefox has no getPermissionLevel; the optional call skips it.
api.notifications.getPermissionLevel?.().then((l) => {
  $("notif").hidden = l !== "denied";
}).catch(() => {});
$("grant").addEventListener("click", async () => {
  if (await api.permissions.request({ origins: ["<all_urls>"] })) $("perm").hidden = true;
});

// A capture that lands while the popup is open starts the poll again.
api.storage.onChanged.addListener(() => render());
addEventListener("pagehide", () => { poller.stop(); hostPort.close(); });
render();
// Ask the host on every open, so a missing install shows now and not after the next browser start.
sendHost({ type: "hello", protocol: PROTOCOL, version: VERSION }).then((reply) => {
  hostReply = reply;
  setIssueLinks();
  render();
});
