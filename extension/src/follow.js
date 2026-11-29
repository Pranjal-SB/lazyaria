// What to do with one download event. No browser globals, so node --test covers it.
//
// d.claim(item) -> null (claimed) or the reason to skip; "inflight" means another event for the
// same url is running. d.runs maps url -> Promise<feedback|null> of the running capture, so a
// second item for the same url waits for it and follows its result.
export async function handleItem(item, d) {
  const url = d.key(item);
  const reason = d.claim(item);
  if (reason !== null && reason !== "inflight") return d.skip(item);
  const lead = reason === null;
  const follow = lead ? undefined : d.runs.get(url);
  let finish;
  if (lead) d.runs.set(url, new Promise((r) => { finish = r; }));
  let fb = null;
  try {
    await d.hold?.(item);
    if (follow) fb = await follow;
    else if (!d.allowed || (await d.allowed(item))) fb = await d.capture(item);
  } catch {
    fb = null; // the browser keeps the download
  } finally {
    if (lead) {
      const released = d.release(item);
      d.runs.delete(url);
      finish(fb);
      await released;
    }
  }
  return fb && !fb.fallback ? d.accept(item) : d.fallback(item);
}
