// What a section is doing at a given scroll progress. Pure functions of
// (beat, p), so a jump, a reload or a scroll back up all land on the right state.
// The feature beats come from data/beats.json, which `go generate` writes from
// the table the live terminal's simulated daemon plays, so the chips and the
// terminal cannot disagree.
import table from '../data/beats.json';

export type Kind = 'wait' | 'dl' | 'warn' | 'done';
export interface Beat { kind: Kind; label: string; pct: number; engine: string }
interface Seg { from: number; to: number; f0: number; f1: number; label?: string; down?: boolean }

// Pane frame choice: the start, the middle of the beat, the end. The two
// sections that are not features show their single recorded frame.
export const frameFor = (file: string, p: number, reduced: boolean): string =>
  file === 'hero.webp' || file === 'roadmap' || file === 'install.sh' || reduced || p >= 0.7 ? `${file}@1` : p < 0.2 ? `${file}@0` : `${file}@0.4`;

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
  const t = (table as Record<string, { doneAtZero: boolean; segs: Seg[] }>)[beat] ?? table.plain;
  if (p <= 0) return t.doneAtZero ? done : waiting;
  const s = t.segs.find((s) => p < s.to) ?? t.segs[t.segs.length - 1];
  const frac = s.f0 + (s.f1 - s.f0) * Math.min(Math.max((p - s.from) / (s.to - s.from), 0), 1);
  const pct = Math.floor(frac * 100);
  if (s.label) return { kind: 'warn', label: s.label, pct, engine: s.down ? s.label : OK };
  return frac >= 1 ? done : { kind: 'dl', label: `↓ ${pct}%`, pct, engine: OK };
}
