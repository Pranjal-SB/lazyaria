function parse(v) {
  const m = /^v?(\d+)\.(\d+)\.(\d+)/.exec(v || "");
  return m && m.slice(1).map(Number);
}

// The host could not be started: lazyaria is not installed for this browser.
export const hostMissing = (reply) => !!reply && !reply.ok && !!reply.error && reply.error.code === "host_missing";

// extVersion is this extension's; reply.version is lazyaria's.
export function versionNote(extVersion, reply) {
  if (!reply) return "";
  if (!reply.ok) return reply.error && reply.error.code === "protocol_mismatch" ? reply.error.text : "";
  const a = parse(extVersion);
  const b = parse(reply.version);
  if (!a || !b) return "";
  for (let i = 0; i < 3; i++) {
    if (a[i] < b[i]) return `The extension (${extVersion}) is older than lazyaria (${reply.version}). Restart the browser to update it.`;
    if (a[i] > b[i]) return `lazyaria (${reply.version}) is older than the extension (${extVersion}). Update lazyaria.`;
  }
  return "";
}
