// One line of the popup's recent list. item is the host's status for the
// entry's token, or undefined when the host no longer knows it.
export function recentRow(entry, item) {
  return `${entry.name} · ${word(entry, item)}`;
}

function word(entry, item) {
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
