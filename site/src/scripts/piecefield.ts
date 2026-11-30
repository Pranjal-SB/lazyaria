// The hero art. A piece map fills out of order from 12 connections, each one
// taking half of the largest range left when it finishes (the way aria2
// splits work). The real headline is sampled into cells and shows through
// the pieces as they land. Only changed cells repaint.
const P = 7; // pitch in CSS px
const SQ = 6; // drawn size
const K = 12; // connections
const QA = [1, 0.7, 0.48, 0.3, 0.16, 0.06]; // calm levels behind text
const B4 = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5];
const CMD = 'laria https://lazyaria.psbhatnagar.in';
const clamp = (v: number, a = 0, b = 1) => (v < a ? a : v > b ? b : v);
type RGB = number[];
const hex = (h: string): RGB => { h = h.replace('#', ''); return [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16)); };
const mix = (x: RGB, y: RGB, t: number): RGB => x.map((v, i) => Math.round(v + (y[i] - v) * t));
// Seeded, so the same page draws the same art.
const rng = ((s) => () => { s = (s + 0x6d2b79f5) | 0; let t = Math.imul(s ^ (s >>> 15), 1 | s); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; })(7);

export interface FieldOptions {
  hero: HTMLElement; canvas: HTMLCanvasElement; h1: HTMLElement;
  typed: HTMLElement; out: HTMLElement; caret: HTMLElement;
  reduced: boolean;
  onTick(progress: number, connections: number, done: boolean): void;
}
export interface Field {
  start(instant?: boolean): void;
  layout(): void;
  setPaused(on: boolean): void;
  progress(): number;
}
type Conn = { h: number; b: number; v: number; base: number };

export function createField(o: FieldOptions): Field {
  const { hero, canvas: cv, h1, typed, out, caret, reduced } = o;
  const cx = cv.getContext('2d')!;
  const css = getComputedStyle(document.documentElement);
  const tok = (n: string) => hex(css.getPropertyValue(n).trim());
  const bg = tok('--bg'), green = tok('--done'), violet = tok('--accent'), fg = tok('--fg'), faint = tok('--faint');
  const base: Record<string, RGB> = { head: mix(violet, [255, 255, 255], 0.6), dl: violet, lo: mix(bg, green, 0.09), mid: mix(bg, green, 0.26), hi: mix(bg, green, 0.62), fg, dot: faint };
  const PAL: Record<string, string[]> = {};
  for (const k in base) PAL[k] = QA.map((a) => 'rgb(' + mix(bg, base[k], a).join(',') + ')');
  const TONES = ['lo', 'mid', 'hi'];

  let W = 0, H = 0, cols = 0, rows = 0, N = 0, dpr = 1;
  let st = new Uint8Array(0), tone = new Uint8Array(0), glyph = new Uint8Array(0), qlev = new Uint8Array(0);
  let tDone = new Float32Array(0), flash = new Float32Array(0);
  let glyphList: number[] = [], conns: Conn[] = [], active: number[] = [], flashes: number[] = [];
  let phase: 'type' | 'fill' | 'done' = 'type';
  let sim = 0, phaseT = 0, doneCount = 0, doneAt = -1, gA = 1, fadeDone = false;
  let dirty = true, visible = true, paused = false, raf = 0, last = 0, lastTick = 0;
  let ptr: { x: number; y: number } | null = null, prevPtr = -1;

  function layout() {
    dpr = Math.min(2, window.devicePixelRatio || 1);
    const r = hero.getBoundingClientRect();
    W = r.width; H = r.height;
    cv.width = Math.round(W * dpr); cv.height = Math.round(H * dpr);
    cv.style.width = W + 'px'; cv.style.height = H + 'px';
    cols = Math.ceil(W / P); rows = Math.ceil(H / P); N = cols * rows;
    st = new Uint8Array(N); tDone = new Float32Array(N); tone = new Uint8Array(N); glyph = new Uint8Array(N); flash = new Float32Array(N); qlev = new Uint8Array(N);
    const lns = [...h1.querySelectorAll('.ln')].map((l) => l.getBoundingClientRect());
    const hr = { left: Math.min(...lns.map((q) => q.left)), right: Math.max(...lns.map((q) => q.right)), top: lns[0].top, bottom: lns[lns.length - 1].bottom };
    const hx0 = (hr.left - r.left) / P, hx1 = (hr.right - r.left) / P, hy0 = (hr.top - r.top) / P, hy1 = (hr.bottom - r.top) / P;
    // tone: brightest in the bottom right, dithered, dimmer near the headline
    for (let y = 0; y < rows; y++) for (let x = 0; x < cols; x++) {
      const nx = x / cols, ny = y / rows;
      const d1 = Math.hypot((nx - 0.97) * 1.15, ny - 1.08), d2 = Math.hypot((nx - 1.05) * 1.5, ny + 0.05);
      let v = 1.25 * Math.pow(Math.max(0, 1 - d1 / 0.8), 1.7) + 0.5 * Math.pow(Math.max(0, 1 - d2 / 0.4), 2) + (rng() - 0.5) * 0.05;
      v *= 0.2 + 0.8 * clamp(Math.hypot(Math.max(hx0 - x, 0, x - hx1), Math.max(hy0 - y, 0, y - hy1)) / 10);
      const th = (B4[(y & 3) * 4 + (x & 3)] + 0.5) / 16;
      tone[y * cols + x] = v > th ? 2 : v > th * 0.45 ? 1 : 0;
    }
    // headline mask: the real headline drawn where it sits, sampled per piece
    const oc = document.createElement('canvas');
    oc.width = Math.ceil(W); oc.height = Math.ceil(H);
    const m = oc.getContext('2d', { willReadFrequently: true })!, cs = getComputedStyle(h1);
    m.font = cs.fontWeight + ' ' + cs.fontSize + ' ' + cs.fontFamily;
    try { m.letterSpacing = cs.letterSpacing; } catch { /* older engines draw without tracking */ }
    m.fillStyle = '#fff'; m.textBaseline = 'alphabetic';
    h1.querySelectorAll('.ln').forEach((ln) => {
      const lr = ln.getBoundingClientRect(), tm = m.measureText(ln.textContent!);
      const asc = tm.fontBoundingBoxAscent || parseFloat(cs.fontSize) * 0.9, des = tm.fontBoundingBoxDescent || parseFloat(cs.fontSize) * 0.25;
      m.fillText(ln.textContent!, lr.left - r.left, lr.top - r.top + (lr.height - (asc + des)) / 2 + asc);
    });
    const gx0 = Math.max(0, Math.floor(hx0) - 1), gx1 = Math.min(cols, Math.ceil(hx1) + 1), gy0 = Math.max(0, Math.floor(hy0) - 1), gy1 = Math.min(rows, Math.ceil(hy1) + 1);
    const id = m.getImageData(0, 0, oc.width, oc.height).data;
    glyphList = [];
    for (let y = gy0; y < gy1; y++) for (let x = gx0; x < gx1; x++) {
      let a = 0, n = 0;
      for (let yy = 0; yy < P; yy += 2) for (let xx = 0; xx < P; xx += 2) {
        const px = x * P + xx, py = y * P + yy;
        if (px >= oc.width || py >= oc.height) continue;
        a += id[(py * oc.width + px) * 4 + 3]; n++;
      }
      if (n && a / n > 255 * 0.36) { glyph[y * cols + x] = 1; glyphList.push(y * cols + x); }
    }
    // calm the art behind text, fading out from each text block
    hero.querySelectorAll('.quiet').forEach((el) => {
      const q = el.getBoundingClientRect(), x0 = q.left - r.left, y0 = q.top - r.top, x1 = x0 + q.width, y1 = y0 + q.height;
      for (let y = Math.max(0, Math.floor((y0 - 60) / P)); y < Math.min(rows, Math.ceil((y1 + 60) / P)); y++)
        for (let x = Math.max(0, Math.floor((x0 - 60) / P)); x < Math.min(cols, Math.ceil((x1 + 60) / P)); x++) {
          const cxp = x * P + 3, cyp = y * P + 3, d = Math.hypot(Math.max(x0 - cxp, 0, cxp - x1), Math.max(y0 - cyp, 0, cyp - y1));
          const l = d < 4 ? 5 : d < 14 ? 4 : d < 26 ? 3 : d < 40 ? 2 : d < 56 ? 1 : 0, i = y * cols + x;
          if (l > qlev[i]) qlev[i] = l;
        }
    });
    dirty = true;
  }

  function drawCell(i: number) {
    const x = (i % cols) * P, y = ((i / cols) | 0) * P, q = qlev[i], s = st[i];
    if (s === 0) {
      cx.clearRect(x, y, P, P);
      if (((i % cols) + ((i / cols) | 0)) % 2 === 0) { cx.fillStyle = PAL.dot[q]; cx.fillRect(x + 2, y + 2, 2, 2); }
      return;
    }
    if (s === 1) cx.fillStyle = tDone[i] - sim > 110 ? PAL.head[q] : PAL.dl[q];
    else if (flash[i] > sim) cx.fillStyle = PAL.dl[q];
    else {
      cx.fillStyle = PAL[TONES[tone[i]]][q];
      if (glyph[i] && gA > 0) { cx.fillRect(x, y, SQ, SQ); cx.globalAlpha = gA; cx.fillStyle = PAL.fg[q]; cx.fillRect(x, y, SQ, SQ); cx.globalAlpha = 1; return; }
    }
    cx.fillRect(x, y, SQ, SQ);
  }
  const drawAll = () => { cx.setTransform(1, 0, 0, 1, 0, 0); cx.clearRect(0, 0, cv.width, cv.height); cx.setTransform(dpr, 0, 0, dpr, 0, 0); for (let i = 0; i < N; i++) drawCell(i); };

  const finish = () => { phase = 'done'; doneAt = sim; h1.classList.add('formed'); tick(true); };
  const take = (i: number, d: number) => { st[i] = 1; tDone[i] = sim + d; active.push(i); };
  const progress = () => (phase === 'type' ? 0 : doneCount / N);
  const live = () => conns.filter((c) => c.h < c.b).length;
  function tick(force = false) {
    if (!force && sim - lastTick < 100) return;
    lastTick = sim;
    o.onTick(progress(), live(), phase === 'done');
  }

  function start(instant = reduced) {
    st.fill(0); flash.fill(0); doneCount = 0; doneAt = -1; gA = 1; fadeDone = false; active = []; flashes = [];
    h1.classList.remove('formed');
    const seg = N / K, speed = seg / 2;
    conns = Array.from({ length: K }, (_, k) => ({ h: Math.floor(k * seg), b: Math.floor((k + 1) * seg), v: speed * (0.7 + rng() * 0.6), base: speed }));
    phase = 'type'; phaseT = sim; typed.textContent = ''; typed.classList.add('on'); out.textContent = ''; caret.style.display = '';
    if (instant) {
      st.fill(2); doneCount = N; phase = 'done'; doneAt = sim - 5000; gA = 0; fadeDone = true;
      typed.textContent = CMD; out.textContent = 'added #1 hero.webp'; caret.style.display = 'none'; h1.classList.add('formed');
      tick(true);
    }
    dirty = true; kick();
  }

  function step(dt: number) {
    if (phase === 'type') {
      const n = Math.floor((sim - phaseT) / 20);
      typed.textContent = CMD.slice(0, n);
      if (n > CMD.length + 6) { phase = 'fill'; phaseT = sim; out.textContent = 'added #1 hero.webp'; caret.style.display = 'none'; }
      return;
    }
    if (phase === 'fill') {
      for (const c of conns) {
        if (c.h >= c.b) {
          // finished: take half of the largest range left
          let big: Conn | null = null;
          for (const k of conns) if (k.b - k.h > (big ? big.b - big.h : 400)) big = k;
          if (!big) continue;
          const mid = big.h + ((big.b - big.h) >> 1);
          c.h = mid; c.b = big.b; big.b = mid;
        }
        c.v += (c.base * (0.55 + rng() * 0.9) - c.v) * 0.08;
        let n = Math.round(c.v * dt);
        while (n-- > 0 && c.h < c.b) { const i = c.h++; if (st[i] === 0) take(i, 40 + rng() * 170); }
      }
    }
    if (ptr) {
      const R = 9, x0 = Math.floor(ptr.x / P), y0 = Math.floor(ptr.y / P);
      for (let y = y0 - R; y <= y0 + R; y++) for (let x = x0 - R; x <= x0 + R; x++) {
        if (x < 0 || y < 0 || x >= cols || y >= rows || (x - x0) ** 2 + (y - y0) ** 2 > R * R) continue;
        const i = y * cols + x;
        if (st[i] === 0 && rng() < 0.35) take(i, 60 + rng() * 200);
        else if (st[i] === 2 && phase === 'done' && flash[i] <= sim && rng() < 0.04) { flash[i] = sim + 120 + rng() * 260; flashes.push(i); }
      }
    }
  }

  function draw() {
    cx.setTransform(dpr, 0, 0, dpr, 0, 0);
    gA = phase !== 'done' ? 1 : clamp(1 - (sim - doneAt) / 650);
    if (dirty) { drawAll(); dirty = false; }
    for (let j = active.length - 1; j >= 0; j--) {
      const i = active[j];
      if (sim >= tDone[i]) { st[i] = 2; doneCount++; active[j] = active[active.length - 1]; active.pop(); }
      drawCell(i);
    }
    for (let j = flashes.length - 1; j >= 0; j--) { const i = flashes[j]; drawCell(i); if (flash[i] <= sim) { flashes[j] = flashes[flashes.length - 1]; flashes.pop(); } }
    if (phase === 'done' && !fadeDone) { for (const i of glyphList) drawCell(i); if (gA <= 0) fadeDone = true; }
    if (prevPtr >= 0) { drawCell(prevPtr); prevPtr = -1; }
    if (ptr) {
      const i = Math.floor(ptr.y / P) * cols + Math.floor(ptr.x / P);
      if (i >= 0 && i < N) { cx.fillStyle = PAL.head[0]; cx.fillRect((i % cols) * P, ((i / cols) | 0) * P, SQ, SQ); prevPtr = i; }
    }
    if (phase === 'fill' && doneCount >= N) finish();
  }
  const needsDraw = () => dirty || phase !== 'done' || ptr || prevPtr >= 0 || flashes.length || active.length || !fadeDone;

  function loop(t: number) {
    raf = 0;
    const dt = Math.min(0.1, (t - last) / 1000);
    last = t;
    sim += dt * 1000; step(dt); tick();
    if (needsDraw()) draw();
    kick();
  }
  // Runs only while the hero is on screen, the tab is visible and the art is not paused.
  function kick() {
    if (reduced) { if (dirty) { cx.setTransform(dpr, 0, 0, dpr, 0, 0); drawAll(); dirty = false; } return; }
    if (raf || paused || !visible || document.hidden || !needsDraw()) return; // settled: nothing to repaint
    last = performance.now();
    raf = requestAnimationFrame(loop);
  }

  if (!reduced) {
    hero.addEventListener('pointermove', (e) => { if (e.pointerType === 'touch') return; const r = hero.getBoundingClientRect(); ptr = { x: e.clientX - r.left, y: e.clientY - r.top }; kick(); });
    hero.addEventListener('pointerleave', () => { ptr = null; dirty = true; kick(); });
    new IntersectionObserver(([en]) => { visible = en.isIntersecting; if (visible) { dirty = true; kick(); } }).observe(hero);
    document.addEventListener('visibilitychange', () => kick());
  }
  return {
    start, layout,
    setPaused(on) { paused = on; if (!on) kick(); },
    progress,
  };
}
