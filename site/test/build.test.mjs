import { test } from 'node:test';
import { requireDist } from './require-dist.mjs';
import assert from 'node:assert/strict';
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const site = join(dirname(fileURLToPath(import.meta.url)), '..');
const dist = join(site, 'dist');

function files(dir) {
  return readdirSync(dir).flatMap((n) => {
    const p = join(dir, n);
    return statSync(p).isDirectory() ? files(p) : [p];
  });
}

requireDist();

test('the simulated daemon uses the site\'s address', async () => {
  const { ORIGIN } = await import('../src/data/site.mjs');
  const go = readFileSync(join(site, '../internal/demo/sim.go'), 'utf8');
  assert.equal(go.match(/const Origin = "([^"]+)"/)?.[1], ORIGIN);
});

test('terminal interface page is built', () => {
  const html = readFileSync(join(dist, 'docs/guides/terminal-interface/index.html'), 'utf8');
  assert.match(html, /The terminal interface/);
});

test('install.sh is served and identical to the root copy', () => {
  assert.ok(readFileSync(join(dist, 'install.sh')).equals(readFileSync(join(site, '..', 'install.sh'))));
});

test('every old path maps to a built page', () => {
  const map = JSON.parse(readFileSync(join(site, 'src/data/old-paths.json'), 'utf8'));
  assert.equal(Object.keys(map).length, readdirSync(join(site, '../docs'), { recursive: true }).filter((f) => f.endsWith('.md')).length);
  for (const [old, now] of Object.entries(map)) {
    assert.ok(old.startsWith('/lazyaria/'), old);
    assert.ok(existsSync(join(dist, now, 'index.html')), `${old} -> ${now}`);
  }
});

test('an old section address leads to the section\'s first page', () => {
  const map = JSON.parse(readFileSync(join(site, 'src/data/old-paths.json'), 'utf8'));
  assert.equal(map['/lazyaria/guides/'], '/docs/guides/terminal-interface/');
  assert.equal(map['/lazyaria/reference/'], '/docs/reference/commands/');
});

test('each section\'s first page is the first item of that section in the sidebar', () => {
  const map = JSON.parse(readFileSync(join(site, 'src/data/old-paths.json'), 'utf8'));
  const config = readFileSync(join(site, 'astro.config.mjs'), 'utf8');
  const sections = [...config.matchAll(/items:\s*\[\s*'docs\/([a-z-]+)\/([a-z-]+)'/g)];
  assert.ok(sections.length >= 4);
  for (const [, dir, first] of sections) assert.equal(map[`/lazyaria/${dir}/`], `/docs/${dir}/${first}/`, dir);
});

test('built docs links point at built pages', () => {
  const pages = files(dist).filter((f) => f.endsWith('.html'));
  for (const f of pages) {
    for (const m of readFileSync(f, 'utf8').matchAll(/href="(\/docs\/[^"#?]*)/g)) {
      const t = m[1];
      assert.ok(existsSync(join(dist, t, 'index.html')) || existsSync(join(dist, t)), `${f}: ${t}`);
    }
    assert.ok(!/href="[^"]*\.md[#"]/.test(readFileSync(f, 'utf8')), `${f} links to a .md file`);
  }
});

test('no private or attribution strings in the output', () => {
  for (const f of files(dist)) {
    if (!/\.(html|css|js|json|txt|xml|svg|sh)$/.test(f)) continue;
    const s = readFileSync(f, 'utf8');
    for (const bad of ['notes/', 'Claude', 'Anthropic']) {
      assert.ok(!s.includes(bad), `${f} contains ${bad}`);
    }
  }
});

test('every released feature docs link resolves to a built page', () => {
  const fs = JSON.parse(readFileSync(join(site, 'src/data/features.json'), 'utf8'));
  for (const f of fs.filter((x) => x.status === 'released')) {
    assert.ok(existsSync(join(dist, f.docs.split('#')[0], 'index.html')), `${f.file}: ${f.docs}`);
  }
});

test('only Azeret Mono and Hanken Grotesk are installed, and there is no specimen page', () => {
  const pkg = JSON.parse(readFileSync(join(site, 'package.json'), 'utf8'));
  const deps = Object.keys(pkg.dependencies);
  for (const gone of ['@fontsource-variable/bricolage-grotesque', '@fontsource-variable/geist', '@fontsource-variable/geist-mono', '@fontsource-variable/inter', '@fontsource/commit-mono', '@fontsource/instrument-serif'])
    assert.ok(!deps.includes(gone), gone);
  for (const want of ['@fontsource-variable/azeret-mono', '@fontsource-variable/hanken-grotesk']) assert.ok(deps.includes(want), want);
  assert.ok(!existsSync(join(dist, 'specimen')));
  assert.ok(!existsSync(join(site, 'src/pages/specimen.astro')));
});

test('the built CSS carries Azeret Mono and Hanken Grotesk, not Bricolage', () => {
  const css = files(join(dist, '_astro')).filter((f) => f.endsWith('.css')).map((f) => readFileSync(f, 'utf8')).join('\n');
  assert.match(css, /Azeret Mono Variable/);
  assert.match(css, /Hanken Grotesk Variable/);
  assert.doesNotMatch(css, /Bricolage|Geist|Commit Mono|Instrument Serif/);
});

test('frames.css defines every class the frame writer can emit', () => {
  const css = readFileSync(join(site, 'src/styles/frames.css'), 'utf8');
  const names = ['bold', 'faint', 'italic', 'reverse', 'underline', 'strike'];
  for (let i = 0; i < 16; i++) names.push(`fg-${i}`, `bg-${i}`);
  for (const n of names) assert.ok(new RegExp(`\\.tui \\.${n}\\s*\\{`).test(css), `frames.css lacks .${n}`);
});

test('the Function runs only for the home page', () => {
  assert.deepEqual(JSON.parse(readFileSync(join(dist, '_routes.json'), 'utf8')), { version: 1, include: ['/'], exclude: [] });
});

test('the wasm and its loader are loaded by content hash', async () => {
  const { createHash } = await import('node:crypto');
  const js = files(join(dist, '_astro')).filter((f) => f.endsWith('.js')).map((f) => readFileSync(f, 'utf8')).join('\n');
  for (const n of ['lazyaria.wasm', 'wasm_exec.js']) {
    const h = createHash('sha256').update(readFileSync(join(dist, 'tui', n))).digest('hex').slice(0, 10);
    assert.ok(js.includes(`/tui/${n}?v=${h}`), `${n}?v=${h}`);
  }
});

test('the monogram icons are published and linked from the home and docs pages', async () => {
  const { monogramSVG } = await import('../src/lib/monogram.mjs');
  assert.equal(readFileSync(join(dist, 'favicon.svg'), 'utf8'), monogramSVG(32));
  for (const [f, px] of [['favicon-16.png', 16], ['favicon-32.png', 32], ['apple-touch-icon.png', 180]]) {
    const b = readFileSync(join(dist, f));
    assert.deepEqual([b.readUInt32BE(16), b.readUInt32BE(20)], [px, px], f);
  }
  for (const page of ['index.html', 'docs/index.html']) {
    const html = readFileSync(join(dist, page), 'utf8');
    assert.match(html, /<link[^>]+href="\/favicon.svg"/, page);
    assert.match(html, /<link[^>]+href="\/favicon-32.png"/, page);
    assert.match(html, /<link[^>]+rel="apple-touch-icon"/, page);
  }
  assert.ok(!readFileSync(join(dist, 'index.html'), 'utf8').includes('href="data:,"'));
});

test('the changelog page renders CHANGELOG.md under one heading', () => {
  const html = readFileSync(join(dist, 'changelog/index.html'), 'utf8');
  const top = readFileSync(join(site, '../CHANGELOG.md'), 'utf8').match(/^## \[(\d+\.\d+\.\d+)\]/m)[1];
  assert.match(html, new RegExp(`<h2[^>]*>\\[${top.replaceAll('.', '\\.')}\\]`));
  assert.equal(html.match(/<h1[ >]/g).length, 1);
});
