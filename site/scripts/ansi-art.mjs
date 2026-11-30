// Writes public/art.ansi: the hero's piece field as 16-colour ANSI text, for
// `curl lazyaria.psbhatnagar.in`. Deterministic; no truecolour, no cursor codes.
// Run from site/: node scripts/ansi-art.mjs
import { writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

export const INSTALL = 'curl -fsSL https://lazyaria.psbhatnagar.in/install.sh | sh';
const COLS = 76;
const ROWS = 12;
const HEAD = ['A download manager', 'for the terminal.'];
const HEAD_ROW = 4;
const B4 = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5];
const E = '\x1b[';
const RESET = `${E}0m`;
const DIM = `${E}90m`;
const GREEN = `${E}32m`;
const BRIGHT = `${E}92m`;
const VIOLET = `${E}35m`;
const FG = `${E}1;97m`;

export function render() {
  // Seeded per call, so every run draws the same art.
  const rng = ((s) => () => {
    s = (s + 0x6d2b79f5) | 0;
    let t = Math.imul(s ^ (s >>> 15), 1 | s);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  })(7);
  const out = [`${DIM}$${RESET} laria https://lazyaria.psbhatnagar.in`, ''];
  for (let y = 0; y < ROWS; y++) {
    let line = '', cur = '';
    // A colour code is written only when the colour changes.
    const put = (c, ch) => { line += (c === cur ? '' : c) + ch; cur = c; };
    const text = y >= HEAD_ROW && y < HEAD_ROW + HEAD.length ? HEAD[y - HEAD_ROW] : '';
    for (let x = 0; x < COLS; x++) {
      if (text && x >= 2 && x < 2 + text.length) { put(FG, text[x - 2]); continue; }
      const nx = x / COLS, ny = y / ROWS;
      // brightest bottom right, dimmer near the headline
      let v = 1.25 * Math.max(0, 1 - Math.hypot((nx - 0.97) * 1.15, ny - 1.08) / 0.8) ** 1.7 + (rng() - 0.5) * 0.05;
      if (y >= HEAD_ROW - 1 && y <= HEAD_ROW + HEAD.length) v *= 0.3;
      const th = (B4[(y & 3) * 4 + (x & 3)] + 0.5) / 16;
      if (v > th) put(v > 0.9 ? BRIGHT : GREEN, '█');
      else if (v > th * 0.45) put(rng() < 0.12 ? VIOLET : GREEN, '▒');
      else put(DIM, '·');
    }
    out.push(line + RESET);
  }
  out.push('', `${DIM}$${RESET} ${INSTALL}${RESET}`);
  return out.join('\n') + '\n';
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  writeFileSync(new URL('../public/art.ansi', import.meta.url), render());
}
