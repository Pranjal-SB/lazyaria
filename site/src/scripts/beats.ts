// What a section is doing at a given scroll progress. Pure functions of
// (beat, p), so a jump, a reload or a scroll back up all land on the right state.
// The feature beats come from data/beats.json, which `go generate` writes from
// the table the live terminal's simulated daemon plays, so the chips and the
// terminal cannot disagree.
import data from '../data/beats.json';

const table = data.beats as Record<string, { doneAtZero: boolean; segs: Seg[] }>;
// The keys of the two sections that are not features.
export const SECTIONS = data.sections;

export type Kind = 'wait' | 'dl' | 'warn' | 'done';
export interface Beat { kind: Kind; label: string; pct: number; engine: string }
interface Seg { from: number; to: number; f0: number; f1: number; label?: string; down?: boolean }

const segIndex = (segs: Seg[], p: number) => { const i = segs.findIndex((s) => p < s.to); return i < 0 ? segs.length - 1 : i; };

// Pane frame choice: the frame recorded for the stretch of the beat that p is in,
// or the one from before the beat starts. The hero and the two sections that
// are not features have a single frame.
export function frameFor(file: string, beat: string, p: number, reduced: boolean): string {
  if (file === 'hero.webp' || file === SECTIONS.roadmap || file === SECTIONS.install) return `${file}@1`;
  const t = table[beat];
  if (reduced && p > 0) p = 1;
  return p <= 0 && !t.doneAtZero ? `${file}@0` : `${file}@s${segIndex(t.segs, p)}`;
}

const OK = 'aria2 ok';
const waiting: Beat = { kind: 'wait', label: 'waiting', pct: 0, engine: OK };

// With reduced motion every started section shows its end state, like its @1 frame.
export function beatState(beat: string, p: number, hero = false, reduced = false): Beat {
  if (reduced && p > 0) p = 1;
  if (hero) {
    const pct = Math.round(Math.min(1, p) * 100);
    return p <= 0 ? waiting : pct >= 100 ? { kind: 'done', label: '✓ done', pct: 100, engine: OK } : { kind: 'dl', label: `↓ ${pct}%`, pct, engine: OK };
  }
  const done: Beat = { kind: 'done', label: '✓ done', pct: 100, engine: OK };
  if (beat === 'roadmap') return waiting; // the roadmap never downloads
  if (beat === 'finished') return p > 0 ? done : waiting;
  const t = table[beat] ?? table.plain;
  if (p <= 0) return t.doneAtZero ? done : waiting;
  const s = t.segs[segIndex(t.segs, p)];
  const frac = s.f0 + (s.f1 - s.f0) * Math.min(Math.max((p - s.from) / (s.to - s.from), 0), 1);
  const pct = Math.floor(frac * 100);
  if (s.label) return { kind: 'warn', label: s.label, pct, engine: s.down ? s.label : OK };
  return frac >= 1 ? done : { kind: 'dl', label: `↓ ${pct}%`, pct, engine: OK };
}
