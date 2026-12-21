import { DOCS_URL, ISSUES_URL } from "./names.js";
import { issueUrl } from "./issues.js";
import { versionNote } from "./version.js";

const api = globalThis.browser ?? globalThis.chrome;
const $ = (id) => document.getElementById(id);
$("docs").href = DOCS_URL;
const isFirefox = typeof globalThis.browser !== "undefined" && typeof globalThis.browser.runtime.getBrowserInfo === "function";

async function render() {
  const { enabled = true, neverSites = [], hostState = null } = await api.storage.local.get({ enabled: true, neverSites: [], hostState: null });
  // lazyaria's version is shown only when the host has already told the extension (hostState).
  const host = hostState && hostState.reply && hostState.reply.version;
  $("issues").href = issueUrl(ISSUES_URL, { browser: isFirefox ? "firefox" : "chromium", userAgent: navigator.userAgent, extension: api.runtime.getManifest().version, lazyaria: host || "" });
  const version = api.runtime.getManifest().version;
  $("versions").textContent = "Extension " + version + " · " + (host ? "lazyaria " + host : "lazyaria not connected");
  const note = versionNote(version, hostState && hostState.reply);
  $("version-note").hidden = !note;
  $("version-note").textContent = note;
  $("enabled").checked = enabled !== false;
  document.querySelector(".wm").classList.toggle("off", enabled === false);
  $("enabled-word").textContent = enabled !== false ? "Capture on" : "Capture off";
  $("none").hidden = neverSites.length > 0;
  const list = $("sites");
  list.replaceChildren();
  for (const host of neverSites) {
    const li = document.createElement("li");
    const t = document.createElement("span");
    t.textContent = host;
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = "Remove";
    b.setAttribute("aria-label", "Remove " + host); // the host is already shown next to it
    b.addEventListener("click", async () => {
      await api.storage.local.set({ neverSites: neverSites.filter((h) => h !== host) });
      await render();
    });
    li.append(t, b);
    list.append(li);
  }
}
$("enabled").addEventListener("change", async (e) => {
  await api.storage.local.set({ enabled: e.target.checked });
  await render();
});
render();
