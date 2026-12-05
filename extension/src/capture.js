// What to capture. No browser globals, so node --test covers it.

const MAX_AGE_MS = 5000;

export const inflightKey = (item) => item.finalUrl || item.url;

function parse(u) {
  try {
    return new URL(u);
  } catch {
    return null;
  }
}

// A host or any parent domain in the set: a.b.com matches b.com, but never the bare "com".
function siteListed(host, sites) {
  const parts = host.split(".");
  for (let i = 0; i < parts.length - 1 || i === 0; i++) {
    if (sites.has(parts.slice(i).join("."))) return true;
  }
  return false;
}

// item: {url, finalUrl, startTime (ISO), incognito, byExtensionId}
// ctx: {now (ms), selfId, enabled, neverSites: Set, inflight: Set, checkAge, posted (url -> bool, optional)}
// posted: after a 301/302/303 the browser GETs the final url, so lazyaria can fetch it too; a 307/308 keeps the POST, logged under the final url, and stays in the browser.
// checkAge is for Firefox onCreated only: Chromium's filename event comes after the headers, which can take long.
// Returns null when the download should go to lazyaria, else the reason it should not.
export function skipReason(item, ctx) {
  if (!ctx.enabled) return "disabled";
  if (item.incognito) return "incognito";
  if (item.byExtensionId && item.byExtensionId === ctx.selfId) return "self";
  const u = parse(inflightKey(item));
  if (!u || !["http:", "https:", "ftp:"].includes(u.protocol)) return "scheme";
  const started = Date.parse(item.startTime);
  if (ctx.checkAge && Number.isFinite(started) && ctx.now - started > MAX_AGE_MS) return "old";
  if (siteListed(u.hostname.toLowerCase(), ctx.neverSites)) return "site";
  if (ctx.posted && ctx.posted(inflightKey(item))) return "post";
  if (ctx.inflight.has(inflightKey(item))) return "inflight";
  return null;
}

// The match pattern that permissions.contains needs for a download's url.
export function originPattern(item) {
  const u = parse(inflightKey(item));
  return u ? `${u.protocol}//${u.host}/*` : null;
}

// Firefox grants host access on demand. Without it cookies.getAll answers [] and a capture would 403.
export async function mayRead(item, contains) {
  const p = originPattern(item);
  if (!p) return false;
  try {
    return await contains({ origins: [p] });
  } catch {
    return false;
  }
}
