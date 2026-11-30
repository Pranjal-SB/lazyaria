// The real terminal interface (a WebAssembly build of the TUI) takes over the
// pane on desktop. The recorded frames stay underneath: they show until the
// program is ready, and again if it fails or the visitor quits it. Scroll
// progress scripts it through the `lazyaria` global; "Take the wheel" hands it
// the keyboard. Nothing here loads on phones, touch screens or with reduced
// motion.
import '@xterm/xterm/css/xterm.css'; // the JS loads lazily; the CSS is a few KB
import features from '../data/features.json';
import frames from '../frames/index.json';
import { beatState, SECTIONS } from './beats';

declare const __WASM_V__: string, __EXEC_V__: string; // content hashes, set at build time
interface Api { load(f: string): void; beat(file: string, p: number): void; select(file: string): void; resize(cols: number, rows: number): void; input(d: string): void; replay(): void }
declare global { var lazyaria: Api | undefined; var lazyariaTerm: unknown; var Go: new () => { importObject: WebAssembly.Imports; run(i: WebAssembly.Instance): Promise<void> } }

// The live terminal has the size the frames were recorded at.
const released = features.filter((f) => f.status === 'released').sort((a, b) => a.order - b.order);
const waiting = features.filter((f) => f.status === 'waiting').sort((a, b) => a.order - b.order);
const COLS = frames.cols, ROWS = frames.rows, TIMEOUT = 10_000;

export function initLive(reduced: boolean): void {
  if (reduced || !matchMedia('(min-width: 1024px) and (pointer: fine)').matches) return;
  const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  const pane = $('pane'), view = $('paneView'), host = $('paneTerm'), label = $('paneLive');
  const wheel = $('paneWheel'), replay = $('paneReplay'), restart = $('paneRestart');
  let state: 'idle' | 'loading' | 'ready' | 'stopped' | 'failed' = 'idle';
  let term: import('@xterm/xterm').Terminal | undefined;
  let module: Promise<WebAssembly.Module> | undefined; // compiled once, instantiated again on Restart
  let interactive = false, onScreen = false, wasActive = false, sel = '', timer = 0, reselect = 0, gen = 0, leftAt = 0;
  const last = { file: pane.dataset.file!, p: +(pane.dataset.progress ?? 0) };

  const warn = (m: string) => console.warn('lazyaria: the live terminal is unavailable (' + m + '); showing the recorded frames');
  // The terminal draws only while it can be seen: on screen and past the hero.
  const active = () => state === 'ready' && onScreen && last.file !== 'hero.webp';
  const words = () => {
    // Written only on a change: the label is a live region for mode changes, not for scrolling.
    const l = interactive ? 'interactive · ctrl+] to leave' : state === 'ready' ? 'live' : 'recorded';
    const w = interactive ? 'Give back the keys' : 'Take the wheel';
    if (label.textContent !== l) label.textContent = l;
    if (wheel.textContent !== w) wheel.textContent = w;
  };

  function scale() {
    if (!host.offsetWidth) return;
    host.style.transform = `scale(${Math.min(1, view.clientWidth / host.offsetWidth)})`;
  }

  // Coming back into view: output was dropped, so ask the program for a full repaint.
  function repaint() {
    const a = active();
    if (a && !wasActive) globalThis.lazyaria?.resize(COLS, ROWS);
    wasActive = a;
  }

  function show() {
    host.classList.toggle('live', state === 'ready' && last.file !== 'hero.webp');
    host.setAttribute('aria-hidden', String(!interactive)); // decoration, except while the visitor types in it
    for (const b of [wheel, replay]) b.hidden = state !== 'ready';
    restart.hidden = state !== 'stopped';
    words();
    repaint();
  }

  // Beats are functions of the scroll position; beat, then select, then select
  // again once the program has seen the state, since the first can land early.
  function follow() {
    if (state !== 'ready' || interactive || !globalThis.lazyaria) return;
    const { file, p } = last;
    show();
    if (file === 'hero.webp') return;
    // The two sections that are not features show a tab: the roadmap is the
    // Waiting tab, and the end of the page is the Finished tab with every release done.
    const pick = file === SECTIONS.roadmap ? waiting[0]?.file : file === SECTIONS.install ? released.at(-1)?.file : file;
    if (!pick) return;
    // A job moves between tabs as its state changes; select it again then, or
    // the terminal would stay on a tab the job has left.
    const key = file + (pick === file ? beatState(features.find((f) => f.file === file)?.beat ?? 'plain', p).kind : '');
    if (key !== sel) {
      sel = key;
      globalThis.lazyaria.beat('hero.webp', 1); // the hero finished above, as in the recorded frames
      // Every other release is a function of where this section sits: done above it, waiting (-1) below,
      // so a jump, a reload mid-page or a scroll back up agree with the chips. The roadmap and the end sit below all.
      const order = features.find((f) => f.file === file)?.order ?? Infinity;
      for (const f of released) if (f.file !== file) globalThis.lazyaria.beat(f.file, f.order < order ? 1 : -1);
      if (pick === file) globalThis.lazyaria.beat(file, p);
      globalThis.lazyaria.select(pick);
      clearTimeout(reselect);
      reselect = window.setTimeout(() => { if (sel === key && !interactive) globalThis.lazyaria?.select(pick); }, 150);
    } else if (pick === file) globalThis.lazyaria.beat(file, p);
  }
  addEventListener('pane:progress', (e) => { Object.assign(last, (e as CustomEvent).detail); follow(); });

  function leave() {
    if (!interactive) return;
    interactive = false;
    leftAt = performance.now();
    sel = ''; // the visitor may have moved the selection; the next beat picks the row again
    host.classList.remove('on');
    wheel.focus({ preventScroll: true });
    show();
    follow();
  }
  function enter() {
    if (state !== 'ready' || interactive) return;
    interactive = true;
    host.classList.add('on');
    show();
    term!.focus();
  }
  wheel.addEventListener('click', () => { if (interactive) leave(); else if (performance.now() - leftAt > 300) enter(); });
  replay.addEventListener('click', () => globalThis.lazyaria?.replay());
  restart.addEventListener('click', () => { void start(); });
  view.addEventListener('click', enter);
  document.addEventListener('pointerdown', (e) => { if (interactive && !pane.contains(e.target as Node)) leave(); });

  // The program is gone, by q, a panic or a quit from the page: frames and Restart.
  function halt() {
    clearTimeout(timer);
    if (state !== 'ready') return;
    interactive = false;
    host.classList.remove('on');
    globalThis.lazyaria = undefined; // a panic leaves its functions behind, and they throw
    state = 'stopped';
    show();
  }
  addEventListener('lazyaria:exit', halt);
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

  async function compile() {
    const r = await fetch('/tui/lazyaria.wasm?v=' + __WASM_V__);
    if (!r.ok) throw new Error('HTTP ' + r.status);
    return WebAssembly.compile(await r.arrayBuffer());
  }

  async function start() {
    if (state === 'loading') return;
    state = 'loading';
    const mine = ++gen;
    show();
    try {
      module ??= compile();
      module.catch(() => { module = undefined; });
      const [{ Terminal }, mod] = await Promise.all([import('@xterm/xterm'), module, goRuntime()]);
      await document.fonts.load('400 12px "JetBrains Mono"');
      term?.dispose();
      host.replaceChildren();
      // Colours and font come from the frames' own CSS, so the two look alike.
      const tui = pane.querySelector('.tui') as HTMLElement, cs = getComputedStyle(tui), c = (n: number) => cs.getPropertyValue('--c' + n).trim();
      const t = (term = new Terminal({
        cols: COLS, rows: ROWS, convertEol: true, scrollback: 0, cursorBlink: false, cursorInactiveStyle: 'none', // the cursor shows only while the visitor types
        fontFamily: getComputedStyle(document.documentElement).getPropertyValue('--font-mono'), fontSize: 12,
        lineHeight: 1, // the font's own height is 15.84 px, which xterm rounds up to the frames' 16 px rows
        theme: {
          background: cs.getPropertyValue('--tui-bg').trim(), foreground: cs.getPropertyValue('--tui-fg').trim(), cursor: c(15),
          black: c(0), red: c(1), green: c(2), yellow: c(3), blue: c(4), magenta: c(5), cyan: c(6), white: c(7),
          brightBlack: c(8), brightRed: c(9), brightGreen: c(10), brightYellow: c(11), brightBlue: c(12), brightMagenta: c(13), brightCyan: c(14), brightWhite: c(15),
        },
      }));
      t.open(host);
      t.textarea!.tabIndex = -1;
      t.textarea!.addEventListener('blur', (e) => { if (e.relatedTarget !== wheel) leave(); }); // alt-tab, browser chrome
      t.onData((d) => globalThis.lazyaria?.input(d));
      // Esc belongs to the program; ctrl+] gives the keys back to the page.
      t.attachCustomKeyEventHandler((e) => {
        if (e.ctrlKey && e.key === ']') { if (e.type === 'keydown') leave(); return false; }
        return true;
      });
      globalThis.lazyariaTerm = {
        cols: COLS, rows: ROWS,
        write: (b: Uint8Array) => { if (mine === gen && (state === 'loading' || active())) t.write(b); },
      };
      scale();
      const go = new Go();
      const instance = await WebAssembly.instantiate(mod, go.importObject);
      timer = window.setTimeout(() => state === 'loading' && fail('no ready signal in 10 s'), TIMEOUT);
      go.run(instance).then(() => {
        if (mine !== gen) return; // an older run ending after Restart is not this instance
        // Timers the program left behind would throw "already exited" in the page.
        (go as unknown as { _scheduledTimeouts: Map<number, number> })._scheduledTimeouts.forEach((t) => clearTimeout(t));
        if (state === 'loading') fail('the program exited before it was ready'); else halt();
      }, (e) => { if (mine !== gen) return; if (state === 'loading') fail(String(e)); else halt(); });
    } catch (e) {
      fail(e instanceof Error ? e.message : String(e));
    }
  }

  // wasm_exec.js is the Go runtime's loader: a classic script that defines Go.
  const goRuntime = () => globalThis.Go ? Promise.resolve() : new Promise<void>((ok, no) => {
    const s = document.createElement('script');
    s.src = '/tui/wasm_exec.js?v=' + __EXEC_V__;
    s.onload = () => ok();
    s.onerror = () => no(new Error('wasm_exec.js failed to load'));
    document.head.append(s);
  });

  new ResizeObserver(scale).observe(view);
  new IntersectionObserver(([e]) => { onScreen = e.isIntersecting; repaint(); }).observe(pane);
  // Start when the pane is within a viewport of the screen.
  const near = new IntersectionObserver(([e]) => { if (e.isIntersecting) { near.disconnect(); void start(); } }, { rootMargin: '100% 0px' });
  near.observe(pane);
  show();
}
