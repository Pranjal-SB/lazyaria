// The toolbar count of captures since the popup was last opened. State lives in storage.session.
export const MISSES = new Set(["post", "error", "refused", "unseen", "no-access"]);

export function badgeLook(state) {
  const { caught = 0, missed = false } = state || {};
  if (missed) return { text: "!", color: "#d97706" };
  return { text: caught > 0 ? String(Math.min(caught, 99)) : "", color: "#16a34a" };
}

export function nextState(state, event) {
  const s = state || { caught: 0, missed: false };
  if (event === "seen") return { caught: 0, missed: false };
  if (event === "missed") return { ...s, missed: true };
  if (event === "caught") return { caught: (s.caught || 0) + 1, missed: !!s.missed };
  return s;
}

export async function applyBadge(action, look) {
  await action.setBadgeBackgroundColor({ color: look.color });
  await action.setBadgeText({ text: look.text });
}
