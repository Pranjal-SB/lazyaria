import { DOCS_URL, PROTOCOL } from "./names.js";
import { sendHost } from "./host.js";
import { recentRow } from "./rows.js";
import { versionNote } from "./version.js";
import { firstPending, removePending, startPending } from "./pending.js";

const api = globalThis.browser ?? globalThis.chrome;
const VERSION = api.runtime.getManifest().version;
const $ = (id) => document.getElementById(id);
$("docs").href = DOCS_URL;

async function addNeverSite(host) {
  const { neverSites = [] } = await api.storage.local.get("neverSites");
  if (!neverSites.includes(host)) await api.storage.local.set({ neverSites: [...neverSites, host] });
  await render();
}

async function render() {
  const local = await api.storage.local.get({ enabled: true, recent: [], neverSites: [], hostState: null });
  const pending = firstPending((await api.storage.session.get("pending")).pending);

  $("enabled").checked = local.enabled !== false;
  $("enabled-word").textContent = local.enabled !== false ? "Capture on" : "Capture off";

  const note = versionNote(VERSION, local.hostState && local.hostState.reply);
  $("note").hidden = !note;
  $("note").textContent = note;

  $("pending").hidden = !pending;
  if (!pending) $("pending-error").hidden = true;
  if (pending) $("pending-name").textContent = pending.name;

  const tokens = local.recent.map((r) => r.token).filter(Boolean);
  let items = [];
  if (tokens.length) {
    const r = await sendHost({ type: "status", protocol: PROTOCOL, version: VERSION, tokens });
    if (r.ok) items = r.items || [];
  }
  const byToken = new Map(items.map((i) => [i.token, i]));
  const list = $("recent");
  list.replaceChildren();
  for (const entry of local.recent) {
    const li = document.createElement("li");
    const text = document.createElement("span");
    text.textContent = recentRow(entry, byToken.get(entry.token));
    li.append(text);
    if (entry.host && !local.neverSites.includes(entry.host)) {
      const b = document.createElement("button");
      b.type = "button";
      b.textContent = "Never capture from " + entry.host;
      b.addEventListener("click", () => addNeverSite(entry.host));
      li.append(b);
    }
    list.append(li);
  }
  $("empty").hidden = local.recent.length > 0;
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
  await render();
});

// Firefox grants host access on demand; the request needs this click's gesture.
api.permissions.contains({ origins: ["<all_urls>"] }).then((ok) => {
  $("perm").hidden = ok;
});
$("grant").addEventListener("click", async () => {
  if (await api.permissions.request({ origins: ["<all_urls>"] })) $("perm").hidden = true;
});

render();
setInterval(render, 2000);
