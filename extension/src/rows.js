// One line of the popup's recent list. item is the host's status for the
// entry's token, or undefined when the host no longer knows it.
export function recentRow(entry, item) {
  const { name, state } = recentParts(entry, item);
  return `${name} · ${state}`;
}

// The same line in two parts, so the popup can give the name the room and keep the state in view.
export function recentParts(entry, item) {
  return { name: entry.name, state: word(entry, item) };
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
  old: "started before lazyaria saw it",
  post: "the file is the answer to a form",
  error: "lazyaria did not answer",
  "no-access": "no access to this site",
  refused: "lazyaria could not take it",
  unseen: "the browser did not show it to lazyaria",
};
export function whyText(why) {
  return WHY[why] || "unknown reason";
}

function word(entry, item) {
  if (entry.outcome === "left") return `left in browser: ${whyText(entry.why)}`;
  if (entry.outcome === "undone") return "downloaded in the browser";
  if (!entry.token) return entry.outcome === "refreshed" ? "link refreshed" : "already in lazyaria";
  if (!item) return "gone";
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
      return "gone";
    default:
      return item.state || "queued";
  }
}

// How the popup draws a state word: its colour class, and the percent for the piece bar (-1: no bar).
export function stateLook(text) {
  const m = /^downloading (\d+)%$/.exec(text);
  if (m) return { cls: "now", pct: Number(m[1]) };
  if (text === "done") return { cls: "done", pct: -1 };
  if (text === "waiting for you") return { cls: "wait", pct: -1 };
  return { cls: text.startsWith("downloading") ? "now" : "", pct: -1 };
}
