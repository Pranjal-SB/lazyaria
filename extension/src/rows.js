// One line of the popup's recent list. item is the host's status for the
// entry's token, or undefined when the host no longer knows it.
export function recentRow(entry, item, answering = true) {
  const { name, state } = recentParts(entry, item, answering);
  return `${name} · ${state}`;
}

// The same line in two parts, so the popup can give the name the room and keep the state in view.
// answering is false while the host does not reply: a row it cannot vouch for says so.
export function recentParts(entry, item, answering = true) {
  const state = word(entry, item, answering);
  const stale = !answering && item && entry.outcome !== "left" && entry.outcome !== "undone" && entry.token;
  return { name: entry.name, state: stale ? `${state} (lazyaria is not answering)` : state };
}

// Which rows offer "Never capture from <host>": the newest row of each host, unless the host is
// already on the list. One button per host, not one per row.
export function neverFlags(entries, neverSites) {
  const seen = new Set();
  return entries.map((e) => {
    if (!e.host || seen.has(e.host)) return false;
    seen.add(e.host);
    return !neverSites.includes(e.host);
  });
}

// Why the browser kept a download, in the popup's words.
const WHY = {
  old: "it had already started before lazyaria saw it",
  post: "it came from a form submit, which lazyaria cannot repeat",
  error: "lazyaria did not answer. Check that it is running",
  "no-access": "this extension has no permission for the site. Allow all sites in the extension settings",
  refused: "lazyaria refused it. See the notification or laria list",
  unseen: "the browser never offered it to lazyaria",
};
export function whyText(why) {
  return WHY[why] || "unknown reason";
}

function word(entry, item, answering) {
  if (entry.outcome === "left") return `Stayed in the browser: ${whyText(entry.why)}`;
  if (entry.outcome === "undone") return "downloaded in the browser";
  if (!entry.token) return entry.outcome === "refreshed" ? "link refreshed" : "already in lazyaria";
  if (!item) return answering ? "no longer in lazyaria" : "lazyaria is not answering";
  switch (item.state) {
    case "active": {
      const pct = item.total > 0 ? Math.floor((item.done * 100) / item.total) : -1;
      return pct >= 0 ? `downloading ${pct}%` : "downloading";
    }
    case "done":
    case "seeding":
      return "done";
    case "paused":
      return /waiting for you/.test(item.label || "") ? "waiting for you" : "paused";
    case "error":
      return "failed";
    case "retry-wait":
      return "retrying";
    case "removed":
      return "no longer in lazyaria";
    default:
      return item.state || "queued";
  }
}

// How the popup draws a state word: its colour class, and the percent for the piece bar (-1: no bar).
export function stateLook(text) {
  const m = /^downloading (\d+)%/.exec(text);
  if (m) return { cls: "now", pct: Number(m[1]) };
  if (text.startsWith("done")) return { cls: "done", pct: -1 };
  if (text.startsWith("waiting for you")) return { cls: "wait", pct: -1 };
  return { cls: text.startsWith("downloading") ? "now" : "", pct: -1 };
}
