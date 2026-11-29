// Drives a Firefox-family browser started with --remote-debugging-port, over WebDriver BiDi.
// usage: node firefox.mjs <port> <extension dir> <url>
// Installs the extension as a temporary add-on, then navigates the first tab to the url.
// Firefox allows one BiDi session, so both happen in this one run.
// Used by the browser end-to-end tests only; it is not part of the extension.
const [port, dir, url] = process.argv.slice(2);
const ws = new WebSocket(`ws://127.0.0.1:${port}/session`);
let n = 0;
const pending = new Map();
ws.onmessage = (e) => {
  const m = JSON.parse(e.data);
  if (pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
};
await new Promise((r, j) => { ws.onopen = r; ws.onerror = () => j(new Error("cannot reach the browser")); });
const send = (method, params = {}) => new Promise((r) => {
  const id = ++n; pending.set(id, r); ws.send(JSON.stringify({ id, method, params }));
});
const must = (m) => { if (m.error) { console.error(JSON.stringify(m)); process.exit(1); } return m.result; };

must(await send("session.new", { capabilities: {} }));
console.log(JSON.stringify(must(await send("webExtension.install", { extensionData: { type: "path", path: dir } }))));
await new Promise((r) => setTimeout(r, 2000)); // let the background page start
const { contexts } = must(await send("browsingContext.getTree", {}));
must(await send("browsingContext.navigate", { context: contexts[0].context, url, wait: "none" }));
await new Promise((r) => setTimeout(r, 500));
process.exit(0);
