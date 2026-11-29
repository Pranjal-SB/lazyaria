import { PROTOCOL } from "./names.js";

// "a=1; b=2": longer path first, then name; the first of a duplicate name wins.
export function cookieHeader(cookies) {
  const sorted = [...cookies].sort((a, b) =>
    (b.path || "").length - (a.path || "").length || (a.name < b.name ? -1 : a.name > b.name ? 1 : 0));
  const seen = new Set();
  const out = [];
  for (const c of sorted) {
    if (seen.has(c.name)) continue;
    seen.add(c.name);
    out.push(`${c.name}=${c.value}`);
  }
  return out.join("; ");
}

export function nameHint(item) {
  const f = item.filename || "";
  return f.slice(Math.max(f.lastIndexOf("/"), f.lastIndexOf("\\")) + 1);
}

export function captureMessage(item, { cookies, userAgent, browser, version, again = false }) {
  const ref = item.referrer || "";
  return {
    type: "capture",
    protocol: PROTOCOL,
    version,
    capture: {
      url: item.finalUrl || item.url,
      referer: /^https?:\/\//i.test(ref) ? ref : "", // the daemon refuses any other scheme
      user_agent: userAgent,
      cookie: cookieHeader(cookies),
      name_hint: nameHint(item),
      size: item.totalBytes ?? item.fileSize ?? 0,
      browser,
      again,
    },
  };
}
