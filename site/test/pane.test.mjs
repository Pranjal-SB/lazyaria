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
    // text from the current simulator, so a stale wasm fails here
    await until(page, /\/home\/you\/Downloads|lazyaria\.psb/);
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

test('Take the wheel: add a download, Esc closes the form inside the TUI, ctrl+] gives the keys back', async () => {
  await open({}, async (page) => {
    await ready(page);
    await jumpTo(page, 'refresh.html', 0.3);
    await settle(page, 'refresh.html');
    const wheel = page.getByRole('button', { name: /take the wheel/i });
    await wheel.click();
    await page.getByRole('button', { name: /give back the keys/i }).waitFor();
    await page.keyboard.press('a');
    await until(page, /paste one or more links/);
    await page.keyboard.type('https://example.com/files/ubuntu-24.04.iso');
    await page.keyboard.press('Enter');
    await until(page, /ubuntu-24\.04\.iso/);
    await page.waitForTimeout(400);
    await shot(page, '3-interactive-added');
    // Esc goes to the TUI: it closes the add form and the pane stays interactive
    await page.keyboard.press('a');
    await until(page, /paste one or more links/);
    await page.keyboard.press('Escape');
    await page.waitForFunction(() => !/paste one or more links/.test(document.querySelector('#paneTerm .xterm-rows').innerText), null, { timeout: 5000 });
    assert.ok(await page.locator('#paneTerm.on').count());
    assert.equal(await page.locator('#paneTerm').getAttribute('aria-hidden'), 'false');
    // the page key bar is off while interactive: nothing scrolled
    assert.ok(await page.evaluate(() => scrollY) > 100);
    await page.keyboard.press('Control+]');
    assert.equal(await page.locator('#paneTerm.on').count(), 0);
    assert.ok(await page.evaluate(() => document.activeElement.id === 'paneWheel'));
    assert.match(await page.locator('#paneLive').innerText(), /live/i);
    await page.keyboard.press('q');
    await page.waitForFunction(() => scrollY < 5, null, { timeout: 5000 });
  });
});

test('on the hero the terminal receives no output; past it, it repaints', async () => {
  await open({}, async (page) => {
    await ready(page);
    await page.evaluate(() => {
      window.__mut = 0;
      new MutationObserver((m) => { window.__mut += m.length; }).observe(document.querySelector('#paneTerm'), { subtree: true, childList: true, characterData: true });
    });
    await page.waitForTimeout(300);
    assert.equal(await page.locator('#pane').getAttribute('data-file'), 'hero.webp');
    await page.evaluate(() => { window.__mut = 0; });
    await page.waitForTimeout(1000);
    assert.equal(await page.evaluate(() => window.__mut), 0);
    await page.evaluate(() => scrollTo(0, 600));
    await settle(page, 'index.html');
    await until(page, /Downloading/); // the whole screen, drawn after the dropped output
    assert.ok(await page.evaluate(() => window.__mut) > 0);
  });
});

test('a click outside the pane gives the keys back', async () => {
  await open({}, async (page) => {
    await ready(page);
    await jumpTo(page, 'refresh.html', 0.3);
    await settle(page, 'refresh.html');
    await page.getByRole('button', { name: /take the wheel/i }).click();
    assert.ok(await page.locator('#paneTerm.on').count());
    await page.mouse.click(100, 800);
    assert.equal(await page.locator('#paneTerm.on').count(), 0);
  });
});

test('off screen the terminal receives no output', async () => {
  await open({}, async (page) => {
    await ready(page);
    await jumpTo(page, 'refresh.html', 0.3);
    await settle(page, 'refresh.html');
    await until(page, /refresh\.html/);
    // rows change only when xterm gets a write (no cursor blink, no scrollback)
    await page.evaluate(() => {
      window.__mut = 0;
      new MutationObserver((m) => { window.__mut += m.length; }).observe(document.querySelector('#paneTerm'), { subtree: true, childList: true, characterData: true, attributes: true });
    });
    await page.waitForTimeout(600);
    assert.ok(await page.evaluate(() => window.__mut) > 0, 'the live pane redraws while visible');
    // the pane is sticky and never leaves the viewport on this page; display:none takes it off screen as far as the observer is concerned
    await page.evaluate(() => { document.querySelector('#pane').style.display = 'none'; });
    await page.waitForTimeout(300);
    await page.evaluate(() => { window.__mut = 0; });
    await page.waitForTimeout(1000);
    assert.equal(await page.evaluate(() => window.__mut), 0);
    // coming back repaints in full
    await page.evaluate(() => { document.querySelector('#pane').style.display = ''; });
    await page.waitForFunction(() => window.__mut > 0);
    await jumpTo(page, 'refresh.html', 0.3);
    await settle(page, 'refresh.html');
    await until(page, /refresh\.html/);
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
