// Draws the "lazyar|ia.laria" wordmark as inline SVG from JetBrains Mono Bold outlines and
// writes it between the wordmark markers of the extension's popup.html and options.html.
// Needs the site's dependencies: (cd site && npm ci), then from the repo root:
//   node tools/exticons/wordmark.mjs
import { createRequire } from 'node:module';
import { readFileSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

const site = createRequire(new URL('../../site/package.json', import.meta.url));
const { create } = await import(pathToFileURL(site.resolve('fontkitten')).href);
const font = create(readFileSync(new URL('../../site/public/fonts/jetbrains-mono-2.304/JetBrainsMono-Bold.woff2', import.meta.url)));
const ADV = 600, SMALL = 0.6, CARET = 118; // em/1000; the small ".laria" is 60% of the size

const word = (text, x0, scale) => {
  let x = x0, out = '';
  for (const ch of text) {
    if (ch !== ' ') {
      const d = font.glyphForCodePoint(ch.codePointAt(0)).path.toSVG();
      out += `<path transform="translate(${x} 0) scale(${scale} ${-scale})" d="${d}"/>`;
    }
    x += ADV * scale;
  }
  return [out, x];
};
const [lazyar, x1] = word('lazyar', 0, 1);
const [ia, x2] = word('ia', x1, 1);
const [dot, x3] = word('.laria', x2, SMALL);
const svg = `<svg class="wm" viewBox="0 -880 ${x3} 1050" role="img" aria-label="lazyaria" fill="currentColor">`
  + `<g class="w-a">${lazyar}</g><rect class="caret" x="${x1 - CARET / 2}" y="-880" width="${CARET}" height="1050"/>`
  + `<g class="w-ia">${ia}</g><g class="w-dot">${dot}</g></svg>`;

const re = /<!-- wordmark -->[\s\S]*?<!-- \/wordmark -->/;
for (const f of ['popup.html', 'options.html']) {
  const p = new URL(`../../extension/src/${f}`, import.meta.url);
  writeFileSync(p, readFileSync(p, 'utf8').replace(re, `<!-- wordmark -->${svg}<!-- /wordmark -->`));
}
