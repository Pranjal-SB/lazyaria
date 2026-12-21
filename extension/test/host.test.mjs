import test from "node:test";
import assert from "node:assert/strict";
import { makeSender } from "../src/host.js";

test("a thrown sendNativeMessage becomes host_missing", async () => {
  const send = makeSender(async () => { throw new Error("Specified native messaging host not found."); });
  const r = await send({ type: "hello" });
  assert.equal(r.ok, false);
  assert.equal(r.error.code, "host_missing");
  assert.match(r.error.text, /laria browser status/);
});
test("a synchronous throw is mapped too", async () => {
  const send = makeSender(() => { throw new Error("x"); });
  assert.equal((await send({})).error.code, "host_missing");
});
test("no reply is host_missing", async () => {
  assert.equal((await makeSender(async () => undefined)({})).error.code, "host_missing");
});
test("a reply passes through, and the host name is sent", async () => {
  let got;
  const send = makeSender(async (name, msg) => { got = [name, msg]; return { ok: true, protocol: 1 }; });
  assert.deepEqual(await send({ type: "hello" }), { ok: true, protocol: 1 });
  assert.deepEqual(got, ["in.psbhatnagar.lazyaria", { type: "hello" }]);
});
