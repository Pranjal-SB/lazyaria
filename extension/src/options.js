import { DOCS_URL, ISSUES_URL } from "./names.js";

const api = globalThis.browser ?? globalThis.chrome;
const $ = (id) => document.getElementById(id);
$("docs").href = DOCS_URL;
$("issues").href = ISSUES_URL;

async function render() {
  const { enabled = true, neverSites = [], hostState = null } = await api.storage.local.get({ enabled: true, neverSites: [], hostState: null });
  // lazyaria's version is shown only when the host has already told the extension (hostState).
  const host = hostState && hostState.reply && hostState.reply.version;
  $("versions").textContent = "extension " + api.runtime.getManifest().version + (host ? " · lazyaria " + host : "");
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
