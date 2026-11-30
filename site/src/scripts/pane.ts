// The pane follows the scroll: the section in view picks the recorded frame,
// and its scroll progress (0 to 1) picks which of the beat's frames shows.
// Scroll drives the pane, never the reverse. Each update is announced as a
// `pane:progress` event on window with { file, p }.
import { beatState, frameFor } from './beats';

interface Item { el: HTMLElement; file: string; beat: string; st: HTMLElement | null }

export function initPane(reduced: boolean, heroProgress: () => number) {
  const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  const pane = $('pane'), view = $('paneView'), strip = $('stripBar');
  const hero = $('hero');
  const frames = new Map<string, HTMLElement>();
  view.querySelectorAll<HTMLElement>('.fr').forEach((f) => frames.set(f.dataset.key!, f));
  const items: Item[] = [{ el: hero, file: 'hero.webp', beat: 'hero', st: null }];
  document.querySelectorAll<HTMLElement>('.sec[data-file]').forEach((el) => items.push({ el, file: el.dataset.file!, beat: el.dataset.beat!, st: el.querySelector('.st') }));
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

  function update() {
    raf = 0;
    const p = progressOf(cur);
    const key = frameFor(cur.file, p, reduced);
    if (key !== shown && frames.has(key)) {
      frames.get(shown)?.setAttribute('hidden', '');
      frames.get(key)!.removeAttribute('hidden');
      shown = key;
      scale();
    }
    pane.dataset.file = cur.file; pane.dataset.progress = p.toFixed(3); pane.dataset.frame = shown;
    // section chips and the phone strip
    for (const it of items) {
      if (!it.st) continue;
      const b = beatState(it.beat, progressOf(it));
      it.st.className = 'st ' + b.kind;
      it.st.textContent = b.kind === 'wait' ? 'waiting' : b.label;
      if (b.kind === 'done' && prevKind.get(it) === 'dl' && !reduced) { it.el.classList.add('landing'); setTimeout(() => it.el.classList.remove('landing'), 800); }
      prevKind.set(it, b.kind);
    }
    const b = beatState(cur.beat, p, cur.file === 'hero.webp');
    $('stripFile').textContent = cur.file;
    $('stripState').textContent = b.label;
    $('stripState').className = 'ss ' + b.kind;
    strip.className = 'sb ' + b.kind;
    strip.style.setProperty('--p', b.pct + '%');
    const k = cur.file + p.toFixed(3);
    if (k !== lastKey) { lastKey = k; dispatchEvent(new CustomEvent('pane:progress', { detail: { file: cur.file, p: +p.toFixed(3) } })); }
  }
  // Reduced motion runs no frame loop: update on the spot.
  const run = () => (reduced ? update() : raf || (raf = requestAnimationFrame(update)));
  addEventListener('scroll', run, { passive: true });
  addEventListener('resize', () => { scale(); run(); });
  new ResizeObserver(scale).observe(view);
  update();
  return { refresh: run, beatOf: () => ({ file: cur.file, beat: cur.beat, hero: cur.file === 'hero.webp' }) };
}
