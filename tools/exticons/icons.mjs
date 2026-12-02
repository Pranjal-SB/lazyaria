// Renders extension/src/icons/{16,32,48,128}.png from the site's monogram.
// Needs rsvg-convert (librsvg). Run from the repo root: node tools/exticons/icons.mjs
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import { monogramSVG } from '../../site/src/lib/monogram.mjs';

for (const size of [16, 32, 48, 128]) {
  const out = fileURLToPath(new URL(`../../extension/src/icons/${size}.png`, import.meta.url));
  const r = spawnSync('rsvg-convert', ['-w', String(size), '-h', String(size), '-o', out], { input: monogramSVG(size) });
  if (r.status !== 0) throw new Error(`rsvg-convert failed for ${size}: ${r.stderr || r.error}`);
}
