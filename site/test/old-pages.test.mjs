import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';
import { execFileSync } from 'node:child_process';

const site = join(dirname(fileURLToPath(import.meta.url)), '..');
const out = mkdtempSync(join(tmpdir(), 'old-pages-'));
execFileSync('node', [join(site, 'scripts/old-pages.mjs'), out]);
const map = JSON.parse(readFileSync(join(site, 'src/data/old-paths.json'), 'utf8'));
import { ORIGIN as NEW } from '../src/data/site.mjs';
const rel = (p) => p.slice('/lazyaria'.length);
const file = (p) => join(out, p.endsWith('/') ? rel(p) + 'index.html' : rel(p));

test('install.sh is identical to the root copy', () => {
  assert.deepEqual(readFileSync(join(out, 'install.sh')), readFileSync(join(site, '../install.sh')));
});

test('targets are plain paths, so nothing needs escaping', () => {
  for (const now of Object.values(map)) assert.match(now, /^\/[a-z0-9/-]*$/);
});

test('every old path redirects to its new address', () => {
  assert.ok(Object.keys(map).length > 10);
  for (const [old, now] of Object.entries(map)) {
    const f = file(old);
    assert.ok(existsSync(f), f);
    const html = readFileSync(f, 'utf8');
    const t = NEW + now;
    assert.ok(html.includes(`<meta http-equiv="refresh" content="0; url=${t}">`), old);
    assert.ok(html.includes(`<link rel="canonical" href="${t}">`), old);
    assert.ok(html.includes(`<a href="${t}">`), old);
  }
});

test('page paths also have an index.html variant', () => {
  for (const old of Object.keys(map).filter((p) => p.endsWith('.html'))) {
    const dir = rel(old).slice(0, -'.html'.length);
    assert.ok(existsSync(join(out, dir, 'index.html')), old);
  }
});

test('404.html sends other paths to the new home', () => {
  const html = readFileSync(join(out, '404.html'), 'utf8');
  assert.ok(html.includes(`url=${NEW}/"`) && html.includes(`<link rel="canonical" href="${NEW}/">`));
});
