// The popup's recent list, in storage.local (area is that storage area). Every write is a
// read-modify-write, so they go through one queue: two at once would lose a row or a mark.
let chain = Promise.resolve();
function update(area, change) {
  const run = chain.then(async () => {
    const { recent = [] } = await area.get("recent");
    const next = change(recent);
    if (next) await area.set({ recent: next });
  });
  chain = run.catch(() => {});
  return run;
}

export function remember(area, entry, max) {
  return update(area, (recent) => [entry, ...recent].slice(0, max));
}

// Marks the entry of a capture the user sent back to the browser. The host forgets its
// token after the undo, so the popup keeps this outcome itself and a later "gone" cannot replace it.
export function markUndone(area, token) {
  if (!token) return Promise.resolve();
  return update(area, (recent) =>
    recent.some((r) => r.token === token) ? recent.map((r) => (r.token === token ? { ...r, outcome: "undone" } : r)) : null);
}
