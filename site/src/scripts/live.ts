// The real terminal interface (a WebAssembly build of the TUI) takes over the
// pane on desktop. The recorded frames stay underneath: they show until the
// program is ready, and again if it fails or the visitor quits it. Scroll
// progress scripts it through the `lazyaria` global; "Take the wheel" hands it
// the keyboard. Nothing here loads on phones, touch screens or with reduced
// motion.
import '@xterm/xterm/css/xterm.css'; // the JS loads lazily; the CSS is a few KB
import features from '../data/features.json';
import frames from '../frames/index.json';

interface Api { load(f: string): void; beat(file: string, p: number): void; select(file: string): void; input(d: string): void; replay(): void }
declare global { var lazyaria: Api | undefined; var lazyariaTerm: unknown; var Go: new () => { importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> } }

// The live terminal has the size the frames were recorded at.
const COLS = frames.cols, ROWS = frames.rows, TIMEOUT = 10_000;

export function initLive(reduced: boolean): void {
  if (reduced || !matchMedia('(min-width: 1024px) and (pointer: fine)').matches) return;
  const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  const pane = $('pane'), view = $('paneView'), host = $('paneTerm'), label = $('paneLive');
  const wheel = $('paneWheel'), replay = $('paneReplay'), restart = $('paneRestart');
  let state: 'idle' | 'loading' | 'ready' | 'stopped' | 'failed' = 'idle';
  let term: import('@xterm/xterm').Terminal | undefined;
  let bytes: ArrayBuffer | undefined, interactive = false, sel = '', timer = 0, reselect = 0;
  const last = { file: pane.dataset.file!, p: +(pane.dataset.progress ?? 0) };

  const warn = (m: string) => console.warn('lazyaria: the live terminal is unavailable (' + m + '); showing the recorded frames');
  const words = () => { label.textContent = interactive ? 'interactive · Esc to leave' : state === 'ready' ? 'live' : 'recorded'; };

  function scale() {
    if (!host.offsetWidth) return;
    host.style.transform = `scale(${Math.min(1, view.clientWidth / host.offsetWidth)})`;
  }

  function show() {
    const hero = last.file === 'hero.webp'; // the hero's own download is drawn by the page
    host.classList.toggle('live', state === 'ready' && !hero);
    for (const b of [wheel, replay]) b.hidden = state !== 'ready';
    restart.hidden = state !== 'stopped';
    words();
  }

  // Beats are functions of the scroll position; select, then beat, then select
  // again once the program has seen the state, since the first can land early.
  function follow() {
    if (state !== 'ready' || interactive || !globalThis.lazyaria) return;
    const { file, p } = last;
    show();
    if (file === 'hero.webp') return;
    if (file !== sel) {
      sel = file;
      globalThis.lazyaria.select(file);
      clearTimeout(reselect);
      reselect = window.setTimeout(() => { if (sel === file && !interactive) globalThis.lazyaria?.select(file); }, 150);
    }
    globalThis.lazyaria.beat(file, p);
  }
  addEventListener('pane:progress', (e) => { Object.assign(last, (e as CustomEvent).detail); follow(); });

  function leave() {
    if (!interactive) return;
    interactive = false;
    sel = ''; // the visitor may have moved the selection; the next beat picks the row again
    host.classList.remove('on');
    term?.blur();
    follow();
    words();
  }
  function enter() {
    if (state !== 'ready' || interactive) return;
    interactive = true;
    host.classList.add('on');
    term!.focus();
    words();
  }
  wheel.addEventListener('click', enter);
  replay.addEventListener('click', () => globalThis.lazyaria?.replay());
  restart.addEventListener('click', () => { void start(); });
  view.addEventListener('click', enter);
  document.addEventListener('pointerdown', (e) => { if (interactive && !pane.contains(e.target as Node)) leave(); });
  addEventListener('lazyaria:exit', () => {
    if (state === 'stopped') return;
    interactive = false;
    host.classList.remove('on');
    state = 'stopped';
    show();
  });
  addEventListener('lazyaria:ready', () => {
    clearTimeout(timer);
    if (state !== 'loading') return;
    state = 'ready';
    globalThis.lazyaria!.load(JSON.stringify(features));
    sel = '';
    scale();
    follow();
  });

  function fail(why: string) {
    clearTimeout(timer);
    state = 'failed'; // not retried; only a program the visitor quit offers Restart
    warn(why);
    show();
  }

  async function start() {
    if (state === 'loading') return;
    state = 'loading';
    show();
    try {
      const [{ Terminal }] = await Promise.all([import('@xterm/xterm'), goRuntime()]);
      if (!bytes) {
        const r = await fetch('/tui/lazyaria.wasm');
        if (!r.ok) throw new Error('HTTP ' + r.status);
        bytes = await r.arrayBuffer();
      }
      await document.fonts.load('400 12px "JetBrains Mono"');
      term?.dispose();
      host.replaceChildren();
      // Colours and font come from the frames' own CSS, so the two look alike.
      const tui = pane.querySelector('.tui') as HTMLElement, cs = getComputedStyle(tui), c = (n: number) => cs.getPropertyValue('--c' + n).trim();
      const t = (term = new Terminal({
        cols: COLS, rows: ROWS, convertEol: true, scrollback: 0, cursorBlink: false,
        fontFamily: getComputedStyle(document.documentElement).getPropertyValue('--font-mono'), fontSize: 12, lineHeight: 1, // the font's own height is 15.84 px, which xterm rounds up to the frames' 16 px rows
        theme: {
          background: cs.getPropertyValue('--tui-bg').trim(), foreground: cs.getPropertyValue('--tui-fg').trim(), cursor: c(15),
          black: c(0), red: c(1), green: c(2), yellow: c(3), blue: c(4), magenta: c(5), cyan: c(6), white: c(7),
          brightBlack: c(8), brightRed: c(9), brightGreen: c(10), brightYellow: c(11), brightBlue: c(12), brightMagenta: c(13), brightCyan: c(14), brightWhite: c(15),
        },
      }));
      t.open(host);
      t.textarea!.tabIndex = -1;
      t.onData((d) => globalThis.lazyaria?.input(d));
      t.attachCustomKeyEventHandler((e) => { if (e.key === 'Escape' && interactive) { if (e.type === 'keydown') leave(); return false; } return true; });
      globalThis.lazyariaTerm = { cols: COLS, rows: ROWS, write: (b: Uint8Array) => t.write(b) };
      scale();
      const go = new Go();
      const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
      timer = window.setTimeout(() => state === 'loading' && fail('no ready signal in 10 s'), TIMEOUT);
      go.run(instance).then(() => {
        // Timers the program left behind would throw "already exited" in the page.
        (go as unknown as { _scheduledTimeouts: Map<number, number> })._scheduledTimeouts.forEach((t) => clearTimeout(t));
      }, (e) => state === 'loading' && fail(String(e)));
    } catch (e) {
      fail(e instanceof Error ? e.message : String(e));
    }
  }

  // wasm_exec.js is the Go runtime's loader: a classic script that defines Go.
  const goRuntime = () => globalThis.Go ? Promise.resolve() : new Promise<void>((ok, no) => {
    const s = document.createElement('script');
    s.src = '/tui/wasm_exec.js';
    s.onload = () => ok();
    s.onerror = () => no(new Error('wasm_exec.js failed to load'));
    document.head.append(s);
  });

  new ResizeObserver(scale).observe(view);
  // Start when the pane is within a viewport of the screen.
  const near = new IntersectionObserver(([e]) => { if (e.isIntersecting) { near.disconnect(); void start(); } }, { rootMargin: '100% 0px' });
  near.observe(pane);
  show();
}
