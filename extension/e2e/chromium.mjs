// Drives a Chromium-family browser started with --remote-debugging-port.
// usage: node chromium.mjs <port> <extension id> eval <js>   run js in an extension page and print the result as JSON
//        node chromium.mjs <port> <extension id> sw <js>     run js in the extension's service worker and print the result as JSON
//        node chromium.mjs <port> <extension id> open <url>  open a page in a new tab
// Used by the browser end-to-end tests only; it is not part of the extension.
const [port, extId, cmd, arg] = process.argv.slice(2);
const version = await (await fetch(`http://127.0.0.1:${port}/json/version`)).json();
const ws = new WebSocket(version.webSocketDebuggerUrl);
let n = 0;
const pending = new Map();
ws.onmessage = (e) => {
  const m = JSON.parse(e.data);
  if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
};
await new Promise((r, j) => { ws.onopen = r; ws.onerror = () => j(new Error("cannot reach the browser")); });
const send = (method, params = {}, sessionId) => new Promise((r) => {
  const id = ++n; pending.set(id, r); ws.send(JSON.stringify({ id, method, params, sessionId }));
});
const must = (m) => { if (m.error) { console.error(JSON.stringify(m.error)); process.exit(1); } return m.result; };

if (cmd === "open") {
  must(await send("Target.createTarget", { url: arg }));
} else if (cmd === "eval") {
  // The popup page runs with the extension's API access; that wakes nothing else up.
  const { targetId } = must(await send("Target.createTarget", { url: `chrome-extension://${extId}/popup.html` }));
  const { sessionId } = must(await send("Target.attachToTarget", { targetId, flatten: true }));
  // A new target starts on about:blank and then loads the popup; evaluating before that
  // load finishes fails with "Execution context was destroyed".
  for (let i = 0; ; i++) {
    const m = await send("Runtime.evaluate", { expression: "location.protocol + document.readyState", returnByValue: true }, sessionId);
    if (m.result?.result?.value === "chrome-extension:complete") break;
    if (i === 100) { console.error("the popup page did not load"); process.exit(1); }
    await new Promise((r) => setTimeout(r, 100));
  }
  const r = must(await send("Runtime.evaluate", { expression: arg, awaitPromise: true, returnByValue: true }, sessionId));
  if (r.exceptionDetails) { console.error(JSON.stringify(r.exceptionDetails)); process.exit(1); }
  console.log(JSON.stringify(r.result.value ?? null));
  await send("Target.closeTarget", { targetId });
} else if (cmd === "sw") {
  // The extension's service worker: unlike an extension page, it does not clear the badge on open.
  let target;
  for (let i = 0; ; i++) {
    const { targetInfos } = must(await send("Target.getTargets"));
    target = targetInfos.find((t) => t.type === "service_worker" && t.url.startsWith(`chrome-extension://${extId}/`));
    if (target) break;
    if (i === 100) { console.error("the extension's service worker did not start"); process.exit(1); }
    await new Promise((r) => setTimeout(r, 100));
  }
  const { sessionId } = must(await send("Target.attachToTarget", { targetId: target.targetId, flatten: true }));
  const r = must(await send("Runtime.evaluate", { expression: arg, awaitPromise: true, returnByValue: true }, sessionId));
  if (r.exceptionDetails) { console.error(JSON.stringify(r.exceptionDetails)); process.exit(1); }
  console.log(JSON.stringify(r.result.value ?? null));
} else {
  console.error("unknown command"); process.exit(2);
}
process.exit(0);
