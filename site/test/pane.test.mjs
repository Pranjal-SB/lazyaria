import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { readFileSync, existsSync, statSync } from 'node:fs';
import { join, dirname, extname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';
import { requireDist } from './require-dist.mjs';

const dist = join(dirname(fileURLToPath(import.meta.url)), '../dist');
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.json': 'application/json', '.woff2': 'font/woff2', '.svg': 'image/svg+xml', '.wasm': 'application/wasm' };
const SHOTS = process.env.SHOTS; // set to a directory to keep screenshots

let server, browser, base;
before(async () => {
  requireDist();
  if (!existsSync(join(dist, 'tui/lazyaria.wasm'))) throw new Error('dist/tui/lazyaria.wasm is missing; run scripts/build-wasm.sh first');
  server = createServer((req, res) => {
    let p = join(dist, decodeURIComponent(new URL(req.url, 'http://x').pathname));
    if (existsSync(p) && statSync(p).isDirectory()) p = join(p, 'index.html');
    if (!p.startsWith(dist) || !existsSync(p)) { res.writeHead(404).end(); return; }
    res.writeHead(200, { 'content-type': types[extname(p)] || 'application/octet-stream' }).end(readFileSync(p));
  });
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  base = `http://127.0.0.1:${server.address().port}/`;
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM || undefined, args: ['--no-sandbox'] });
});
after(async () => { await browser?.close(); server?.close(); });

// Opens the page; fn gets the page, the wasm requests seen and the console warnings.
// The browser's own "Failed to load resource" line for a 404 is not a page error.
async function open(opts, fn, { route } = {}) {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, ...opts });
  const page = await ctx.newPage();
  const errors = [], warns = [], wasm = [];
  page.on('console', (m) => {
    if (m.type() === 'error' && !/Failed to load resource/.test(m.text())) errors.push(m.text());
    if (m.type() === 'warning') warns.push(m.text());
  });
  page.on('pageerror', (e) => errors.push(String(e)));
  page.on('request', (r) => /\/lazyaria\.wasm$/.test(r.url()) && wasm.push(r.url()));
  if (route) await page.route('**/lazyaria.wasm', route);
  await page.goto(base);
  try { await fn(page, { wasm, warns }); } finally { await ctx.close(); }
  assert.deepEqual(errors, []);
}

const ready = (page) => page.evaluate(() => new Promise((r) => (window.lazyaria ? r() : addEventListener('lazyaria:ready', r, { once: true }))));
const text = (page) => page.locator('#paneTerm .xterm-rows').innerText();
const shot = (page, name) => SHOTS && page.screenshot({ path: join(SHOTS, name + '.png') });
const jumpTo = (page, file, f) => page.evaluate(([file, f]) => {
  const s = document.querySelector(`section[data-file="${file}"]`).getBoundingClientRect();
  scrollTo(0, s.top + scrollY - innerHeight * 0.7 + s.height * f);
}, [file, f]);
const settle = (page, file) => page.waitForFunction((f) => document.querySelector('#pane').dataset.file === f, file);
const until = (page, re, ms = 8000) => page.waitForFunction(([src]) => new RegExp(src).test(document.querySelector('#paneTerm .xterm-rows')?.innerText ?? ''), [re.source], { timeout: ms });

test('the real interface follows the scroll: refresh mid-beat shows the expired link', async () => {
  await open({}, async (page) => {
    await ready(page);
    await jumpTo(page, 'refresh.html', 0.45);
    await settle(page, 'refresh.html');
    await until(page, /refresh\.html[\s\S]*expired|expired[\s\S]*refresh\.html/i);
    assert.ok(await page.locator('#paneTerm.live').count());
    await page.waitForTimeout(400);
    await shot(page, '1-refresh-mid');
  });
});

test('the crash beat shows the engine restarting', async () => {
  await open({}, async (page) => {
    await ready(page);
    await jumpTo(page, 'crash-safe.html', 0.4);
    await settle(page, 'crash-safe.html');
    await until(page, /restarting/i);
    await page.waitForTimeout(400);
    await shot(page, '2-crash-mid');
  });
});

test('Take the wheel: add a download, Esc gives the keys back to the page', async () => {
  await open({}, async (page) => {
    await ready(page);
    await jumpTo(page, 'refresh.html', 0.3);
    await settle(page, 'refresh.html');
    await page.getByRole('button', { name: /take the wheel/i }).click();
    await page.keyboard.press('a');
    await page.keyboard.type('https://example.com/files/ubuntu-24.04.iso');
    await page.keyboard.press('Enter');
    await until(page, /ubuntu-24\.04\.iso/);
    await page.waitForTimeout(400);
    await shot(page, '3-interactive-added');
    // the page key bar is off while interactive: nothing scrolled, no toast
    assert.ok(await page.evaluate(() => scrollY) > 100);
    await page.keyboard.press('Escape');
    await page.keyboard.press('q');
    await page.waitForFunction(() => scrollY < 5, null, { timeout: 5000 });
  });
});

test('pressing q in the interface shows the frames and a Restart that starts a fresh one', async () => {
  await open({}, async (page) => {
    await ready(page);
    await jumpTo(page, 'refresh.html', 0.3);
    await settle(page, 'refresh.html');
    await page.getByRole('button', { name: /take the wheel/i }).click();
    await page.keyboard.press('q');
    await page.getByRole('button', { name: /restart/i }).waitFor({ state: 'visible' });
    assert.equal(await page.locator('#paneTerm.live').count(), 0);
    assert.ok(await page.locator('#pane .fr:not([hidden])').count() === 1);
    await page.getByRole('button', { name: /restart/i }).click();
    await ready(page);
    await until(page, /refresh\.html/);
  });
});

test('wasm 404: the frame stays, one warning, no errors, no retry', async () => {
  await open({}, async (page, { wasm, warns }) => {
    await jumpTo(page, 'refresh.html', 0.45);
    await settle(page, 'refresh.html');
    await page.waitForTimeout(1500);
    assert.equal(await page.locator('#pane .fr:not([hidden])').count(), 1);
    assert.ok(await page.locator('#pane .fr:not([hidden])').isVisible());
    assert.equal(await page.locator('#paneTerm.live').count(), 0);
    assert.equal(warns.filter((w) => /lazyaria/i.test(w)).length, 1, warns.join('|'));
    assert.equal(wasm.length, 1);
    await shot(page, '4-wasm-404');
  }, { route: (r) => r.fulfill({ status: 404 }) });
});

test('reduced motion: the wasm is never fetched', async () => {
  await open({ reducedMotion: 'reduce' }, async (page, { wasm }) => {
    await jumpTo(page, 'refresh.html', 0.45);
    await page.waitForTimeout(1500);
    assert.deepEqual(wasm, []);
    assert.equal(await page.locator('#paneTerm *').count(), 0); // nothing was built
  });
});

test('under 1024 px: the wasm is never fetched', async () => {
  await open({ viewport: { width: 900, height: 800 } }, async (page, { wasm }) => {
    await jumpTo(page, 'refresh.html', 0.45);
    await page.waitForTimeout(1500);
    assert.deepEqual(wasm, []);
  });
});
