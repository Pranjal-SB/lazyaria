// Header wordmark: "lazy" is done, "aria" is still downloading, a caret is stalled in the r,
// and ".laria" trails in dim. Hover or focus finishes the word. Reduced motion draws it once.
const SIZE = 17, SUF = 0.6, SUFFIX = '.laria', FONT = (s: number) => `700 ${s}px "JetBrains Mono"`;
const ease = (k: number) => 1 - Math.pow(1 - Math.min(1, Math.max(0, k)), 3);
const tok = (n: string) => getComputedStyle(document.documentElement).getPropertyValue(n).trim();
const dprNow = () => Math.min(2, window.devicePixelRatio || 1);
const layer = (w: number, h: number) => { const c = document.createElement('canvas'); c.width = w; c.height = h; return c; };

type G = ReturnType<typeof setup>;

function setup(cv: HTMLCanvasElement) {
  const dpr = dprNow(), size = SIZE;
  const m = document.createElement('canvas').getContext('2d')!;
  m.font = FONT(100);
  const adv = (m.measureText('lazyaria').width / 100) * size, sufSize = size * SUF;
  const sufAdv = (m.measureText(SUFFIX).width / 100) * size * SUF;
  const W = Math.ceil(adv + sufAdv + 4), H = Math.ceil(size * 1.36);
  cv.width = Math.round(W * dpr); cv.height = Math.round(H * dpr); cv.style.width = W + 'px';
  const o = layer(cv.width, cv.height), ox = o.getContext('2d', { willReadFrequently: true })!;
  ox.scale(dpr, dpr); ox.font = FONT(size); ox.fillStyle = '#fff';
  const base = size * 1.04; ox.fillText('lazyaria', 1, base);
  const split = Math.round((1 + adv / 2) * dpr), endX = Math.round((1 + adv) * dpr);
  const cd = Math.max(2, Math.round((size / 8.5) * dpr));
  const acols = Math.ceil((endX - split) / cd), rows = Math.ceil(o.height / cd);
  const id = ox.getImageData(0, 0, o.width, o.height).data, ink: [number, number][] = [];
  for (let ax = 0; ax < acols; ax++) for (let y = 0; y < rows; y++) {
    let a = 0;
    for (let yy = y * cd; yy < Math.min(o.height, (y + 1) * cd); yy++)
      for (let xx = split + ax * cd; xx < Math.min(endX, split + (ax + 1) * cd); xx++) a += id[(yy * o.width + xx) * 4 + 3];
    if (a > 255 * 0.08 * cd) ink.push([ax, y]); // column-major: left to right
  }
  return { cv, o, dpr, size, base, split, cd, acols, ink, n: ink.length, sufSize, adv, key: '' };
}

// Per ink cell: 2 done, 0 missing. caret is the stalled column, -1 once the word is complete.
function state(g: G, e: number, now: number, hover: boolean, hT: number, reduced: boolean) {
  const st = new Uint8Array(g.n), col = Math.floor(g.acols * 0.52 * ease(e / 1600));
  for (let i = 0; i < g.n; i++) st[i] = g.ink[i][0] < col ? 2 : 0;
  let caret = col, sufA = 1;
  const h = hover ? (reduced ? 1 : ease((now - hT) / 700)) : 0;
  if (h > 0) {
    for (let i = 0; i < g.n; i++) if (i < h * g.n) st[i] = 2;
    caret = Math.max(caret, Math.ceil(h * g.acols)); sufA = 1 - h;
  }
  const blink = !reduced && h < 1 && Math.floor(now / 400) % 3 === 2;
  return { st, caret: h >= 1 ? -1 : caret, blink, sufA };
}

function draw(g: G, S: ReturnType<typeof state>, link: HTMLElement) {
  link.dataset.wm = S.caret < 0 ? 'done' : 'stalled';
  const key = S.st.join('') + S.caret + S.blink + S.sufA.toFixed(2);
  if (key === g.key) return;
  g.key = key;
  const { o, cd, split } = g, c = g.cv.getContext('2d')!, W = o.width, H = o.height;
  c.clearRect(0, 0, W, H);
  const tint = (color: string, mask: HTMLCanvasElement) => {
    const l = layer(W, H), lx = l.getContext('2d')!;
    lx.drawImage(o, 0, 0); lx.globalCompositeOperation = 'destination-in'; lx.drawImage(mask, 0, 0);
    lx.globalCompositeOperation = 'source-in'; lx.fillStyle = color; lx.fillRect(0, 0, W, H); c.drawImage(l, 0, 0);
  };
  const mk = (fill: (kx: CanvasRenderingContext2D) => void) => { const k = layer(W, H), kx = k.getContext('2d')!; kx.fillStyle = '#000'; fill(kx); return k; };
  tint(tok('--fg'), mk((kx) => kx.fillRect(0, 0, split, H)));
  const cells = (want: number) => mk((kx) => g.ink.forEach(([ax, y], i) => { if (S.st[i] === want) kx.fillRect(split + ax * cd, y * cd, cd, cd); }));
  tint(tok('--faint'), cells(0));
  tint(tok('--fg'), cells(2));
  if (S.caret >= 0 && !S.blink) {
    c.fillStyle = tok('--accent');
    const top = Math.max(0, Math.round((g.base - 1.02 * g.size) * g.dpr)), bot = Math.min(H, Math.round((g.base + 0.3 * g.size) * g.dpr));
    c.fillRect(split + S.caret * cd, top, Math.max(Math.round(2 * g.dpr), Math.round(cd * 0.4)), bot - top);
  }
  if (S.sufA > 0.01) {
    c.save(); c.scale(g.dpr, g.dpr); c.globalAlpha = S.sufA; c.font = FONT(g.sufSize); c.fillStyle = tok('--dim');
    c.fillText(SUFFIX, 1 + g.adv + g.size * 0.02, g.base); c.restore();
  }
}

export function initWordmark(reduced: boolean): void {
  const link = document.getElementById('brand'), cv = document.getElementById('wm') as HTMLCanvasElement | null;
  if (!link || !cv) return;
  const T0 = performance.now();
  let g: G | undefined, hovered = false, focused = false, hover = false, hT = 0;
  const paint = () => {
    if (!g) return; // hover or focus before the font has loaded
    const now = performance.now();
    draw(g, state(g, reduced ? 1e9 : now - T0, now, hover, hT, reduced), link);
  };
  const sync = () => {
    const next = hovered || focused;
    if (next === hover) return;
    hover = next; hT = performance.now(); paint();
  };
  link.addEventListener('pointerenter', () => { hovered = true; sync(); });
  link.addEventListener('pointerleave', () => { hovered = false; sync(); });
  link.addEventListener('focus', () => { focused = true; sync(); });
  link.addEventListener('blur', () => { focused = false; sync(); });

  document.fonts.load(FONT(SIZE)).then(() => {
    g = setup(cv);
    cv.hidden = false; link.classList.add('drawn');
    paint();
    if (!reduced) setInterval(() => { if (!document.hidden) paint(); }, 100);
    let w = innerWidth, d = devicePixelRatio;
    addEventListener('resize', () => {
      if (innerWidth === w && devicePixelRatio === d) return;
      w = innerWidth; d = devicePixelRatio; g = setup(cv); paint();
    });
  });
}
