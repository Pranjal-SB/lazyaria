// The pane follows the scroll: the section in view picks the recorded frame,
// and its scroll progress (0 to 1) picks which of the beat's frames shows.
// Scroll drives the pane, never the reverse. Each update is announced as a
// `pane:progress` event on window with { file, p }.
import { beatState, frameFor } from './beats';
import { pageProgress } from './progress';

interface Item { el: HTMLElement; file: string; beat: string; st: HTMLElement | null }

export function initPane(reduced: boolean, heroProgress: () => number) {
  const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  const pane = $('pane'), view = $('paneView'), strip = $('stripBar');
  const hero = $('hero'), bar = $('paneBar');
  const frames = new Map<string, HTMLElement>();
  view.querySelectorAll<HTMLElement>('.fr').forEach((f) => frames.set(f.dataset.key!, f));
  const items: Item[] = [{ el: hero, file: 'hero.webp', beat: 'hero', st: null }];
  document.querySelectorAll<HTMLElement>('section[data-file]').forEach((el) => items.push({ el, file: el.dataset.file!, beat: el.dataset.beat!, st: el.querySelector('.st') }));
  const inBand = new Set<Item>();
  let cur = items[0], shown = '', raf = 0, lastKey = '';
  const prevKind = new Map<Item, string>();

  // The section crossing a line 70% down the viewport, where its progress starts is the one being read.
  const band = new IntersectionObserver((es) => {
    for (const e of es) { const it = items.find((i) => i.el === e.target)!; e.isIntersecting ? inBand.add(it) : inBand.delete(it); }
    for (const it of items) if (inBand.has(it)) cur = it;
    run();
  }, { rootMargin: '-69% 0px -30% 0px' });
  items.forEach((i) => band.observe(i.el));
  new IntersectionObserver(([e]) => document.body.classList.toggle('in-hero', e.intersectionRatio > 0.35), { threshold: [0, 0.35] }).observe(hero);

  function progressOf(it: Item): number {
    if (it.file === 'hero.webp') return heroProgress();
    const r = it.el.getBoundingClientRect();
    return Math.min(1, Math.max(0, (innerHeight * 0.7 - r.top) / r.height));
  }

  function scale() {
    const fr = frames.get(shown);
    if (!fr || !view.clientWidth) return;
    const s = Math.min(1, view.clientWidth / fr.offsetWidth);
    fr.style.transform = `scale(${s})`;
    view.style.height = Math.ceil(fr.offsetHeight * s) + 'px';
  }

  const seen = new Map<Item, string>();
  const text = (el: HTMLElement, v: string) => { if (el.textContent !== v) el.textContent = v; };
  const cls = (el: HTMLElement, v: string) => { if (el.className !== v) el.className = v; };

  function update() {
    raf = 0;
    // read every rect first, then write only what changed
    const ps = items.map(progressOf);
    const p = ps[items.indexOf(cur)];
    const key = frameFor(cur.file, cur.beat, p, reduced);
    if (key !== shown && frames.has(key)) {
      frames.forEach((f, k) => { f.hidden = k !== key; });
      shown = key;
      scale();
    }
    const w = Math.round(pageProgress() * 100) + '%';
    if (bar.style.width !== w) bar.style.width = w;
    const pd = p.toFixed(3);
    if (pane.dataset.file !== cur.file) pane.dataset.file = cur.file;
    if (pane.dataset.progress !== pd) pane.dataset.progress = pd;
    if (pane.dataset.frame !== shown) pane.dataset.frame = shown;
    const ci = items.indexOf(cur);
    items.forEach((it, i) => {
      if (!it.st) return;
      const b = i > ci && ps[i] <= 0 ? { kind: 'wait', label: 'waiting' } : beatState(it.beat, ps[i], false, reduced), sig = b.kind + b.label;
      if (seen.get(it) === sig) return;
      cls(it.st, 'st ' + b.kind);
      text(it.st, b.kind === 'wait' ? 'waiting' : b.label);
      if (b.kind === 'done' && prevKind.get(it) === 'dl' && !reduced) { it.el.classList.add('landing'); setTimeout(() => it.el.classList.remove('landing'), 800); }
      prevKind.set(it, b.kind);
      seen.set(it, sig);
    });
    const b = beatState(cur.beat, p, cur.file === 'hero.webp', reduced);
    text($('stripFile'), cur.file);
    text($('stripState'), b.label);
    cls($('stripState'), 'ss ' + b.kind);
    cls(strip, 'sb ' + b.kind);
    const pc = b.pct + '%';
    if (strip.style.getPropertyValue('--p') !== pc) strip.style.setProperty('--p', pc);
    const k = cur.file + pd;
    if (k !== lastKey) { lastKey = k; dispatchEvent(new CustomEvent('pane:progress', { detail: { file: cur.file, p: +pd } })); }
  }
  // Reduced motion runs no frame loop: update on the spot.
  const run = () => (reduced ? update() : raf || (raf = requestAnimationFrame(update)));
  addEventListener('scroll', run, { passive: true });
  addEventListener('resize', () => { scale(); run(); });
  new ResizeObserver(scale).observe(view);
  // Arriving mid-page: start on the section under the reading line, not the hero.
  for (const it of items) { const r = it.el.getBoundingClientRect(); if (r.top <= innerHeight * 0.7 && r.bottom > innerHeight * 0.7) cur = it; }
  document.body.classList.toggle('in-hero', cur === items[0] && scrollY < innerHeight * 0.65);
  update();
  return { refresh: run, beatOf: () => ({ file: cur.file, beat: cur.beat, hero: cur.file === 'hero.webp' }) };
}
