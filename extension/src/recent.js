// Marks the recent entry of a capture the user sent back to the browser. The host forgets its
// token after the undo, so the popup keeps this outcome itself and a later "gone" cannot replace it.
// area is a storage area (storage.local).
export async function markUndone(area, token) {
  if (!token) return;
  const { recent = [] } = await area.get("recent");
  if (!recent.some((r) => r.token === token)) return;
  await area.set({ recent: recent.map((r) => (r.token === token ? { ...r, outcome: "undone" } : r)) });
}
