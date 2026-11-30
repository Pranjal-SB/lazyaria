// What a section is doing at a given scroll progress. Pure functions of
// (beat, p), so a jump, a reload or a scroll back up all land on the right state.
export type Kind = 'wait' | 'dl' | 'warn' | 'done';
export interface Beat { kind: Kind; label: string; pct: number; engine: string }

// Pane frame choice: the start, the middle of the beat, the end.
export const frameFor = (file: string, p: number, reduced: boolean): string =>
  file === 'hero.webp' || reduced || p >= 0.7 ? `${file}@1` : p < 0.2 ? `${file}@0` : `${file}@0.4`;

// With reduced motion every started section shows its end state, like its @1 frame.
export function beatState(beat: string, p: number, hero = false, reduced = false): Beat {
  if (reduced && p > 0) p = 1;
  const pct = Math.round(Math.min(1, p / (hero ? 1 : 0.7)) * 100);
  const mid = p >= 0.2 && p < 0.7;
  if (p <= 0) return { kind: 'wait', label: 'waiting', pct: 0, engine: 'aria2 ok' };
  if (beat === 'expired' && mid) return { kind: 'warn', label: 'link expired', pct, engine: 'aria2 ok' };
  if (beat === 'crash' && mid) return { kind: 'warn', label: 'aria2 restarting', pct, engine: 'aria2 restarting' };
  if (pct >= 100) return { kind: 'done', label: '✓ done', pct: 100, engine: 'aria2 ok' };
  return { kind: 'dl', label: `↓ ${pct}%`, pct, engine: 'aria2 ok' };
}
