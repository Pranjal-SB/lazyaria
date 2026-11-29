import test from "node:test";
import assert from "node:assert/strict";
import { createPoller, isLive, diffRows } from "../src/poll.js";
import { makePortClient } from "../src/host.js";

function timers() {
  const q = [];
  return { q, set: (f, ms) => { q.push({ f, ms }); return q.length; }, clear: () => {}, fire: async () => { await q.shift().f(); } };
}
const tick = () => new Promise((r) => setImmediate(r));

test("polls again only while something is live, one request at a time", async () => {
  const t = timers();
  let inFlight = 0, maxInFlight = 0, n = 0;
  const p = createPoller({
    request: async () => { inFlight++; maxInFlight = Math.max(maxInFlight, inFlight); await tick(); inFlight--; return { n: ++n }; },
    apply: () => {},
    live: (r) => r.n < 3,
    setTimer: t.set, clearTimer: t.clear, delay: 2000,
  });
  p.kick(); p.kick(); // a second kick during a request does nothing
  await tick(); await tick();
  assert.equal(t.q.length, 1);
  assert.equal(t.q[0].ms, 2000);
  await t.fire(); await tick(); await tick();
  await t.fire(); await tick(); await tick();
  assert.equal(n, 3);
  assert.equal(t.q.length, 0, "nothing live: no timer");
  assert.equal(maxInFlight, 1);
  p.kick(); await tick(); await tick();
  assert.equal(n, 4, "a kick restarts a stopped poller");
});
test("a failed request ends the chain and stop() prevents more", async () => {
  const t = timers();
  const p = createPoller({ request: async () => { throw new Error("x"); }, apply: () => {}, live: () => true, setTimer: t.set, clearTimer: t.clear });
  p.kick(); await tick(); await tick();
  assert.equal(t.q.length, 0);
  const p2 = createPoller({ request: async () => ({}), apply: () => {}, live: () => true, setTimer: t.set, clearTimer: t.clear });
  p2.stop(); p2.kick(); await tick();
  assert.equal(t.q.length, 0);
});
test("isLive: queued, active, waiting and unknown states poll; finished ones do not", () => {
  const live = (items) => isLive({ ok: true, items });
  assert.equal(live([{ state: "active" }]), true);
  assert.equal(live([{ state: "queued" }]), true);
  assert.equal(live([{ state: "retry-wait" }]), true);
  assert.equal(live([{ state: "paused", label: "waiting for you (from browser)" }]), true);
  assert.equal(live([{ state: "done" }, { state: "error" }, { state: "removed" }, { state: "paused", label: "paused" }]), false);
  assert.equal(isLive({ ok: false }), false);
  assert.equal(isLive(null), false);
});
test("diffRows: same rows only update text; other changes rebuild", () => {
  const a = [{ key: "a", text: "x · downloading 1%", never: true }, { key: "b", text: "y · queued", never: false }];
  const same = [{ ...a[0], text: "x · downloading 2%" }, a[1]];
  assert.deepEqual(diffRows(a, same), { rebuild: false, updates: [{ index: 0, text: "x · downloading 2%" }] });
  assert.deepEqual(diffRows(a, a), { rebuild: false, updates: [] });
  assert.equal(diffRows(a, [a[0]]).rebuild, true);
  assert.equal(diffRows(a, [a[1], a[0]]).rebuild, true);
  assert.equal(diffRows(a, [{ ...a[0], never: false }, a[1]]).rebuild, true);
});

function fakePort() {
  const sent = [];
  const port = {
    sent, closed: false,
    postMessage: (m) => sent.push(m),
    disconnect: () => { port.closed = true; },
    onMessage: { addListener: (f) => { port.msg = f; } },
    onDisconnect: { addListener: (f) => { port.gone = f; } },
  };
  return port;
}
test("the port client opens one port, matches replies in order and closes", async () => {
  let opened = 0;
  const port = fakePort();
  const c = makePortClient(() => { opened++; return port; });
  const a = c.send({ type: "status" });
  port.msg({ ok: true, n: 1 });
  assert.deepEqual(await a, { ok: true, n: 1 });
  const b = c.send({ type: "status" });
  port.msg({ ok: true, n: 2 });
  assert.deepEqual(await b, { ok: true, n: 2 });
  assert.equal(opened, 1);
  assert.equal(port.sent.length, 2);
  c.close();
  assert.equal(port.closed, true);
});
test("a disconnect answers host_missing and the next send reopens", async () => {
  let opened = 0;
  const ports = [];
  const c = makePortClient(() => { opened++; const p = fakePort(); ports.push(p); return p; });
  const a = c.send({});
  ports[0].gone();
  assert.equal((await a).error.code, "host_missing");
  const b = c.send({});
  ports[1].msg({ ok: true });
  assert.equal((await b).ok, true);
  assert.equal(opened, 2);
});
test("a connect that throws is host_missing", async () => {
  const c = makePortClient(() => { throw new Error("no host"); });
  assert.equal((await c.send({})).error.code, "host_missing");
});
test("a host that never answers times out", async () => {
  const port = fakePort();
  const c = makePortClient(() => port, 20);
  assert.equal((await c.send({})).error.code, "host_missing");
  assert.equal(port.closed, true);
});
