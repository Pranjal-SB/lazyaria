// The idle gag: two minutes without input and the daemon "exits"; any input wakes it.
export function watchIdle(ms: number, onIdle: () => void, onWake: () => void): void {
  let idle = false;
  let timer = 0;
  const arm = () => { clearTimeout(timer); timer = window.setTimeout(() => { idle = true; onIdle(); }, ms); };
  const wake = () => { if (idle) { idle = false; onWake(); } arm(); };
  for (const e of ['scroll', 'pointermove', 'pointerdown', 'touchstart', 'wheel', 'keydown']) addEventListener(e, wake, { passive: true });
  arm();
}
