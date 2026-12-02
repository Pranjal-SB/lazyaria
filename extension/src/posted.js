// Urls the browser recently requested with a method other than GET (a form submit).
// No browser globals, so node --test covers it.
// shortcut: in memory only, so a worker killed between the POST and the download event forgets it; the POST wakes the worker and the download follows within seconds, so persist only if that shows up.
export function createPostLog({ ttlMs, max }) {
  const seen = new Map(); // url -> time noted; Map order is oldest first
  return {
    note(url, now) {
      url = url.split("#")[0];
      seen.delete(url);
      seen.set(url, now);
      while (seen.size > max) seen.delete(seen.keys().next().value);
    },
    has(url, now) {
      url = url.split("#")[0];
      const t = seen.get(url);
      return t !== undefined && now - t <= ttlMs;
    },
  };
}
