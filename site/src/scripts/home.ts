// Homepage entry: wires the hero art, the pane, the header readout, the keys
// and the idle gag. The recorded pane needs none of this to be readable.
import { createField } from './piecefield';
import { initPane } from './pane';
import { initLive } from './live';
import { initShots } from './shots';
import { initFavicon } from './favicon';
import { initWordmark } from './wordmark';
import { initKeys, toast } from './keys';
import { watchIdle } from './idle';
import { beatState } from './beats';

const $ = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const reduced = matchMedia('(prefers-reduced-motion: reduce)').matches;

let paused = false, idle = false;
const hSpd = $('hSpd'), hBar = $('hBar'), hEta = $('hEta'), hEng = $('hEng'), heroStat = $('heroStat');
const set = (el: HTMLElement, s: string) => { if (el.textContent !== s) el.textContent = s; };

let beat = beatState('hero', 0, true, reduced), file = 'hero.webp';
function readout() {
  const run = beat.kind === 'dl' && !paused && !idle && !reduced;
  const mib = run ? 1.2 + 1.6 * Math.abs(Math.sin(performance.now() / 900)) : 0; // decorative
  set(hSpd, mib ? mib.toFixed(1) + ' MiB/s' : '0 B/s');
  hBar.style.width = Math.min(100, mib / 12 * 100 * 3) + '%';
  set(hEta, idle ? 'idle; any key wakes it' : paused ? 'paused' : file + '  ' + beat.label);
  hEta.classList.toggle('warn', beat.kind === 'warn' && !idle);
  hEng.className = 'eng ' + (idle ? 'off' : beat.engine !== 'aria2 ok' ? 'bad' : '');
  set(hEng.lastElementChild as HTMLElement, idle ? 'daemon idle' : beat.engine);
}

const field = createField({
  hero: $('hero'), canvas: $('field') as HTMLCanvasElement, h1: $('h1'), typed: $('typed'), out: $('cmdout'), caret: $('caret'), reduced,
  onTick(p, conns, done) {
    set(heroStat, done ? 'hero.webp · done' : `hero.webp · ${conns} connections · ${Math.floor(p * 100)}%`);
    pane.refresh();
  },
});
const pane = initPane(reduced, () => field.progress());
initLive(reduced);
initShots(reduced);
initFavicon(reduced);
initWordmark(reduced);

addEventListener('pane:progress', (e) => {
  const { file: f, p } = (e as CustomEvent).detail;
  file = f;
  const el = document.querySelector<HTMLElement>(`section[data-file="${f}"]`);
  beat = beatState(el?.dataset.beat ?? 'hero', p, !el, reduced);
  readout();
});

initKeys({
  reduced,
  pause: () => { paused = !paused; field.setPaused(paused); readout(); return paused; },
  replay: () => { field.start(reduced); },
});
watchIdle(120_000,
  () => { idle = true; field.setPaused(true); readout(); toast('Idle. The daemon would exit now. Any key wakes it.'); },
  () => { idle = false; field.setPaused(paused); readout(); toast('Awake. The daemon started again.'); });

if (!reduced) setInterval(() => { if (!document.hidden) readout(); }, 500);

let width = innerWidth;
const relayout = () => { const wasDone = field.progress() >= 1; field.layout(); field.start(wasDone || reduced); };
let t = 0;
addEventListener('resize', () => {
  clearTimeout(t);
  t = window.setTimeout(() => { if (innerWidth !== width) { width = innerWidth; relayout(); } }, 150); // ignore phone toolbar height changes
});
document.fonts.ready.then(() => {
  field.layout();
  // Arriving mid-page: the hero is off screen, so it is already downloaded.
  field.start(reduced || scrollY > innerHeight * 0.5);
  readout();
});
