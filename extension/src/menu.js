// The "Download video with lazyaria" context menu and the payload its click
// shares with the popup's page button. No browser globals, so node --test covers it.
import { firstParty } from "./cookies.js";
import { pageCaptureMessage } from "./request.js";

export const MENU_ID = "lazyaria-page";

export const pageCanCapture = (url) => /^https?:\/\//i.test(url || "");

// A video or audio element's own url only when the daemon can fetch it directly; otherwise the page.
export function menuUrl(info) {
  if (info.srcUrl && pageCanCapture(info.srcUrl)) return info.srcUrl;
  return info.linkUrl || info.pageUrl || "";
}

// Firefox answers to menus, Chromium to contextMenus.
export function registerMenus(api, onClick) {
  const menus = api.menus ?? api.contextMenus;
  menus.create({ id: MENU_ID, title: "Download video with lazyaria", contexts: ["page", "link", "video", "audio"] });
  menus.onClicked.addListener((info, tab) => onClick(menuUrl(info), tab));
}

// The wire shape of one cookie: nothing the browser adds beyond what the host reads.
export function slimCookie(c) {
  const o = { name: c.name, value: c.value, domain: c.domain, path: c.path, secure: !!c.secure, httpOnly: !!c.httpOnly };
  if (typeof c.expirationDate === "number") o.expirationDate = c.expirationDate;
  return o;
}

// Every cookie of the page's registrable domain (yt-dlp visits sibling hosts such as a CDN).
// shortcut: the last two labels, as in firstParty; an IP or single label stays whole.
// On Firefox a browser with first-party isolation rejects the plain query, so ask again with the first party.
export async function pageCookies(tab, getAll, isFirefox) {
  let host = "";
  try { host = new URL(tab.url).hostname; } catch { return []; }
  const domain = /^[\d.]+$|^\[/.test(host) ? host : host.split(".").slice(-2).join(".");
  const q = { domain };
  if (tab.cookieStoreId) q.storeId = tab.cookieStoreId;
  const tries = isFirefox ? [q, { ...q, firstPartyDomain: firstParty(tab) }] : [q];
  for (const t of tries) {
    try {
      return (await getAll(t)).map(slimCookie);
    } catch { /* next */ }
  }
  return [];
}

// One capture.page message for the menu click and the popup button alike.
// tab: {url, cookieStoreId?}; getAll is cookies.getAll bound to the caller's api.
export async function pageMessage(tab, { getAll, isFirefox, version }) {
  return pageCaptureMessage(tab.url, {
    cookies: await pageCookies(tab, getAll, isFirefox),
    userAgent: navigator.userAgent,
    browser: isFirefox ? "firefox" : "chromium",
    version,
  });
}
