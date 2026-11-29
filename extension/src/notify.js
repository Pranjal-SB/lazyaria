// Notifications. What a click does is kept in storage.session under the
// notification id, so a click that wakes a fresh worker still knows it.
const api = globalThis.browser ?? globalThis.chrome;

const key = (id) => `n:${id}`;

// extra: {token, url, name, item}; the buttons come from feedback().
export async function show(fb, extra) {
  const id = `lz-${crypto.randomUUID()}`;
  const opts = {
    type: "basic",
    iconUrl: api.runtime.getURL("icons/128.png"),
    title: fb.title,
    message: fb.text || " ",
  };
  if (fb.buttons.length) opts.buttons = fb.buttons.map((b) => ({ title: b.title }));
  const actions = fb.buttons.map((b) => b.action);
  if (actions.length) await api.storage.session.set({ [key(id)]: { ...extra, actions } });
  await api.notifications.create(id, opts);
}

// onAction(action, extra) runs for a button click, or for a click on the body
// (which does the first action; that is how Firefox, with no buttons, works).
export function listen(onAction) {
  const run = async (id, index) => {
    const k = key(id);
    const got = (await api.storage.session.get(k))[k];
    api.notifications.clear(id);
    if (!got) return;
    await api.storage.session.remove(k);
    const action = got.actions[index];
    if (action) await onAction(action, got);
  };
  api.notifications.onButtonClicked.addListener((id, i) => run(id, i));
  api.notifications.onClicked.addListener((id) => run(id, 0));
}
