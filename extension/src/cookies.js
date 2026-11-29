// Cookies for a download. No browser globals, so node --test covers it.
import { inflightKey } from "./capture.js";

// shortcut: the last two labels, not the public suffix list; wrong for a.co.uk. Only used where
// Firefox first-party isolation is on, and the cookies for that case come back empty, not leaked.
export function firstParty(item) {
  for (const u of [item.referrer, inflightKey(item)]) {
    try {
      return new URL(u).hostname.split(".").slice(-2).join(".");
    } catch { /* next */ }
  }
  return "";
}

// getAll is cookies.getAll. Firefox: omit firstPartyDomain (null would merge every first-party
// partition's cookies); a browser with first-party isolation on rejects that, so ask again with
// the download's first party.
export async function getCookies(item, getAll, isFirefox) {
  const q = { url: inflightKey(item) };
  if (item.cookieStoreId) q.storeId = item.cookieStoreId;
  const tries = isFirefox ? [q, { ...q, firstPartyDomain: firstParty(item) }] : [q];
  for (const t of tries) {
    try {
      return await getAll(t);
    } catch { /* next */ }
  }
  return [];
}

// Only what Download again and Undo need, nothing secret.
export const slim = (i) => ({ url: i.url, finalUrl: i.finalUrl, referrer: i.referrer, filename: i.filename, totalBytes: i.totalBytes, fileSize: i.fileSize, cookieStoreId: i.cookieStoreId });

export function downloadOptions(url, name, cookieStoreId) {
  const o = { url, conflictAction: "uniquify" };
  if (name) o.filename = name;
  if (cookieStoreId) o.cookieStoreId = cookieStoreId;
  return o;
}
