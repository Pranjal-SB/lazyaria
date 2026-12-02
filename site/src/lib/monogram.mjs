// The "la" monogram as SVG: the l solid, a violet caret, the a cut into cells
// shaded like the TUI legend (done solid, downloading checker, not yet dots).
import { GLYPHS } from '../data/monogram.mjs';

const INK = '#f4f1f8', VIOLET = '#8b6cff';

function layout(size) {
  const { l, a } = GLYPHS;
  const lw = (l.maxX - l.minX) / 10, aw = (a.maxX - a.minX) / 10, H = l.maxY / 10, g1 = 9, cw100 = 9;
  const W = lw + g1 + cw100 + g1 + aw;
  const k = Math.min((0.8 * size) / W, (0.72 * size) / H), s = k / 10;
  const x0 = Math.round((size - W * k) / 2), base = Math.round((size + H * k) / 2);
  const ax = Math.round(x0 + (lw + g1 + cw100 + g1) * k);
  const aTop = Math.round(base - a.maxY * s), aH = base - aTop + 1, awd = Math.ceil(aw * k) + 1;
  const legend = size >= 64;
  const cell = legend ? Math.max(4, Math.round(aH / 6)) : Math.max(1, Math.round(aH / 4));
  const cols = Math.ceil(awd / cell), rows = Math.ceil(aH / cell);
  return { l, a, lw, g1, k, s, x0, base, ax, aTop, legend, cell, cols, rows, n: cols * rows };
}

// p: download progress in [0, 1], or null for the static icon.
export function pieces(size, p) {
  const { n } = layout(size);
  return { n, done: Math.round(n * (p ?? 0.45)), now: p === null ? Math.round(n * 0.15) : p < 1 ? Math.max(1, Math.round(n * 0.12)) : 0 };
}

/** @param {number} size @param {number | null} [p] */
export function monogramSVG(size, p = null) {
  const L = layout(size);
  const { l, a, s, x0, base, ax, aTop, legend, cell, cols, rows, k } = L;
  const { done, now } = pieces(size, p);
  const gap = legend ? Math.max(1, Math.round(cell * 0.12)) : 0, q = Math.max(1, Math.round(cell / 4));
  const idle = legend ? '#b8b3c4' : '#4d4659';
  const mg = Math.max(1, Math.round(0.09 * size));
  let cells = '', i = 0;
  for (let x = 0; x < cols; x++) for (let y = 0; y < rows; y++, i++) {
    const [fill, w] = i < done ? [INK, cell] : i < done + now ? [legend ? `url(#checker${size})` : VIOLET, cell - gap] : [legend ? `url(#dots${size})` : idle, cell - gap];
    cells += `<rect x="${ax + x * cell}" y="${aTop + y * cell}" width="${w}" height="${w}" fill="${fill}"/>`;
  }
  const defs = legend
    ? `<pattern id="checker${size}" width="${2 * q}" height="${2 * q}" patternUnits="userSpaceOnUse" x="${ax}" y="${aTop}"><rect width="${q}" height="${q}" fill="${VIOLET}"/><rect x="${q}" y="${q}" width="${q}" height="${q}" fill="${VIOLET}"/></pattern>`
      + `<pattern id="dots${size}" width="${2 * q}" height="${2 * q}" patternUnits="userSpaceOnUse" x="${ax}" y="${aTop}"><rect width="${q}" height="${q}" fill="${idle}"/></pattern>`
    : '';
  const caret = p !== null && p >= 1 ? '' : `<rect class="caret" x="${Math.round(x0 + (L.lw + L.g1) * k)}" y="${mg}" width="${Math.max(1, Math.round(9 * k))}" height="${size - 2 * mg}" fill="${VIOLET}"/>`;
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${size}" height="${size}" viewBox="0 0 ${size} ${size}">`
    + `<defs>${defs}<clipPath id="a${size}"><path transform="translate(${ax - a.minX * s} ${base}) scale(${s} ${-s})" d="${a.d}"/></clipPath></defs>`
    + `<rect width="${size}" height="${size}" rx="${Math.round(0.16 * size)}" fill="#09080c"/>`
    + `<path transform="translate(${x0 - l.minX * s} ${base}) scale(${s} ${-s})" d="${l.d}" fill="${INK}"/>`
    + `<g clip-path="url(#a${size})">${cells}</g>${caret}</svg>`;
}
