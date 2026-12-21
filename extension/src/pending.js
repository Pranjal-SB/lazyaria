// Captures waiting for the user's Start (ask mode), in storage.session under "pending":
// {token: {token, name}}. No browser globals, so node --test covers it.

export async function addPending(session, e) {
  const { pending = {} } = await session.get("pending");
  if (pending[e.token]) return;
  await session.set({ pending: { ...pending, [e.token]: { token: e.token, name: e.name } } });
}

export async function removePending(session, token) {
  const { pending = {} } = await session.get("pending");
  delete pending[token];
  if (Object.keys(pending).length) await session.set({ pending });
  else await session.remove("pending");
}

export const firstPending = (pending) => Object.values(pending || {})[0];

// send(token) asks the host to start it. Returns "" when started, else the error text; the entry stays on an error.
export async function startPending(session, token, send) {
  const r = await send(token);
  if (!r || !r.ok) return ((r && r.error && r.error.text) || "lazyaria could not start it.") + " Open lazyaria and start it there.";
  await removePending(session, token);
  return "";
}
