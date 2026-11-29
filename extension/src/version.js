function parse(v) {
  const m = /^v?(\d+)\.(\d+)\.(\d+)/.exec(v || "");
  return m && m.slice(1).map(Number);
}

// extVersion is this extension's; reply.version is lazyaria's.
export function versionNote(extVersion, reply) {
  if (!reply) return "";
  if (!reply.ok) return reply.error && reply.error.code === "protocol_mismatch" ? reply.error.text : "";
  const a = parse(extVersion);
  const b = parse(reply.version);
  if (!a || !b) return "";
  for (let i = 0; i < 3; i++) {
    if (a[i] < b[i]) return "restart the browser to update the extension";
    if (a[i] > b[i]) return "update lazyaria";
  }
  return "";
}
