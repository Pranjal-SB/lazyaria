// Constants the hero art (src/scripts/piecefield.ts) and the curl art
// (scripts/ansi-art.mjs) share, so the two cannot drift apart.
export const B4 = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5];
export const HEADLINE = ['A download manager', 'for the terminal.'];
export const SEED = 7;
// Seeded, so the same page draws the same art.
export const seeded = (s) => () => { s = (s + 0x6d2b79f5) | 0; let t = Math.imul(s ^ (s >>> 15), 1 | s); t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t; return ((t ^ (t >>> 14)) >>> 0) / 4294967296; };
