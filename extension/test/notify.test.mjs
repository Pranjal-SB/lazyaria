import test from "node:test";
import assert from "node:assert/strict";
import { feedback } from "../src/messages.js";

// A stub of the extension API, set before notify.js is loaded.
const store = {};
const created = [];
const handlers = {};
globalThis.chrome = {
  runtime: { getURL: (p) => p },
  storage: { session: {
    set: async (o) => Object.assign(store, o),
    get: async (k) => ({ [k]: store[k] }),
    remove: async (k) => { delete store[k]; },
  } },
  notifications: {
    create: async (id, opts) => { created.push({ id, opts }); },
    clear: () => {},
    onClicked: { addListener: (f) => { handlers.click = f; } },
    onButtonClicked: { addListener: (f) => { handlers.button = f; } },
  },
};
const notify = await import("../src/notify.js");
const ok = (outcome) => ({ ok: true, outcome, item: { name: "f.iso" } });

test("Firefox: no buttons on the notification, and a body click runs the action", async () => {
  const fb = feedback(ok("started"), { buttonsSupported: false });
  assert.deepEqual(fb.actions, ["undo"]);
  await notify.show(fb, { token: "t" });
  const { id, opts } = created.at(-1);
  assert.equal(opts.buttons, undefined);
  const seen = [];
  notify.listen(async (a, x) => { seen.push([a, x.token]); });
  await handlers.click(id);
  assert.deepEqual(seen, [["undo", "t"]]);
});

test("Chromium: buttons are set, and a button click picks the action", async () => {
  const fb = feedback(ok("started"), { buttonsSupported: true });
  assert.deepEqual(fb.actions, ["undo"]);
  await notify.show(fb, { token: "u" });
  const { id, opts } = created.at(-1);
  assert.equal(opts.buttons.length, 1);
  const seen = [];
  notify.listen(async (a) => { seen.push(a); });
  await handlers.button(id, 0);
  assert.deepEqual(seen, ["undo"]);
});

test("no action means nothing is stored", () => {
  assert.deepEqual(feedback(ok("refreshed"), { buttonsSupported: false }).actions, []);
  assert.deepEqual(feedback({ ok: false }, { buttonsSupported: false }).actions, []);
});
