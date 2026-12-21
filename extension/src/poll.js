// The popup's status poll. No browser globals, so node --test covers it.

// request() -> Promise<reply>; apply(reply) draws it; live(reply) says whether to ask again.
// One request at a time: the next timer is set only after the reply is applied.
export function createPoller({ request, apply, live, delay = 2000, setTimer = setTimeout, clearTimer = clearTimeout }) {
  let timer = null;
  let running = false;
  let stopped = false;
  async function tick() {
    if (running || stopped) return;
    running = true;
    timer = null;
    let r = null;
    try {
      r = await request();
    } catch { /* ends the chain; the next kick tries again */ }
    running = false;
    if (stopped || r === null) return;
    apply(r);
    if (live(r)) timer = setTimer(tick, delay);
  }
  return {
    kick() { if (!running && timer === null && !stopped) tick(); },
    stop() { stopped = true; if (timer !== null) clearTimer(timer); timer = null; },
  };
}

// A row needs another look while its download is queued, running, waiting for the user or in a
// state this extension does not know. Finished, failed, gone and plainly paused ones do not.
export function isLive(reply) {
  if (!reply || !reply.ok) return false;
  return (reply.items || []).some((i) => {
    if (["done", "seeding", "error", "removed"].includes(i.state)) return false;
    if (i.state === "paused") return /waiting for you/.test(i.label || "");
    return true;
  });
}

// prev and next: [{key, text, never}]. Same keys in the same order with the same buttons only
// change text, so the DOM (and keyboard focus) stays.
export function diffRows(prev, next) {
  const same = prev.length === next.length && prev.every((p, i) => p.key === next[i].key && p.never === next[i].never && p.undo === next[i].undo);
  if (!same) return { rebuild: true, updates: [] };
  const updates = [];
  next.forEach((n, index) => { if (n.text !== prev[index].text) updates.push({ index, text: n.text }); });
  return { rebuild: false, updates };
}
