// A killed event page can leave a Firefox download paused. saved is the url set the last page
// held in flight; any paused download for one of those urls is resumed.
export async function resumeStranded({ saved, search, resume }) {
  const urls = new Set(Object.keys(saved || {}));
  if (!urls.size) return;
  for (const d of await search({ state: "in_progress", paused: true })) {
    if (urls.has(d.finalUrl) || urls.has(d.url)) await Promise.resolve(resume(d.id)).catch(() => {});
  }
}
