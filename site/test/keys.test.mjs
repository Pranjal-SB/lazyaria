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

let server, browser, base;
before(async () => {
  requireDist();
  server = createServer((req, res) => {
    let p = join(dist, decodeURIComponent(new URL(req.url, 'http://x').pathname));
    if (existsSync(p) && statSync(p).isDirectory()) p = join(p, 'index.html');
    if (!p.startsWith(dist) || !existsSync(p)) { res.writeHead(404).end(); return; }
    res.writeHead(200, { 'content-type': types[extname(p)] || 'application/octet-stream' }).end(readFileSync(p));
  });
  await new Promise((r) => server.listen(0, '127.0.0.1', r));
  base = `http://127.0.0.1:${server.address().port}`;
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM || undefined, args: ['--no-sandbox'] });
});
after(async () => { await browser?.close(); server?.close(); });

// Counts clipboard writes and copy events before any page script runs.
async function open(path, fn) {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const page = await ctx.newPage();
  const errors = [];
  page.on('console', (m) => m.type() === 'error' && !/Failed to load resource/.test(m.text()) && errors.push(m.text()));
  page.on('pageerror', (e) => errors.push(String(e)));
  await page.addInitScript(() => {
    window.__clip = 0;
    try { navigator.clipboard.writeText = () => { window.__clip++; return Promise.resolve(); }; } catch {}
    document.addEventListener('copy', () => { window.__clip++; });
  });
  await page.goto(base + path);
  try { await fn(page); } finally { await ctx.close(); }
  assert.deepEqual(errors, []);
}

const keys = 'a q r ? ';
// Nothing the page does on these keys: no scroll, no copy, no overlay, no toast.
async function untouched(page, y) {
  assert.equal(await page.evaluate(() => scrollY), y);
  assert.equal(await page.evaluate(() => window.__clip), 0);
  assert.equal(await page.locator('dialog#keys[open]').count(), 0);
  assert.equal(await page.locator('#toast.on').count(), 0);
}

test('docs pages have no key bar, no keys dialog and no toast', async () => {
  await open('/docs/', async (page) => {
    assert.equal(await page.locator('.keybar, dialog#keys, #toast').count(), 0);
  });
});

test('docs pages keep the static favicon', async () => {
  await open('/docs/', async (page) => {
    await page.evaluate(() => scrollTo(0, 2000));
    await page.waitForTimeout(300);
    assert.equal(await page.locator('link[rel$="icon"][type="image/svg+xml"]').getAttribute('href'), '/favicon.svg');
  });
});

test('typing a q r ? and space in the Starlight search box does nothing to the page', async () => {
  await open('/docs/guides/terminal-interface/', async (page) => {
    await page.evaluate(() => scrollTo(0, 300));
    const y = await page.evaluate(() => scrollY);
    await page.locator('site-search button').first().click();
    const input = page.locator('dialog[open] input').first();
    await input.waitFor();
    await page.keyboard.type(keys);
    assert.equal(await input.inputValue(), keys);
    await untouched(page, y);
  });
});

test('typing a q r ? and space in the interactive pane does nothing to the page', async () => {
  await open('/', async (page) => {
    await page.evaluate(() => new Promise((r) => (window.lazyaria ? r() : addEventListener('lazyaria:ready', r, { once: true }))));
    await page.evaluate(() => {
      const s = document.querySelector('section[data-file="refresh.html"]').getBoundingClientRect();
      scrollTo(0, s.top + scrollY - innerHeight * 0.7 + s.height * 0.3);
    });
    await page.waitForFunction(() => document.querySelector('#pane').dataset.file === 'refresh.html');
    await page.getByRole('button', { name: /take the wheel/i }).click();
    await page.locator('#paneWheel[aria-pressed="true"]').waitFor();
    const y = await page.evaluate(() => scrollY);
    await page.keyboard.press('a'); // the add form opens inside the terminal; the rest is typed into it
    await page.waitForFunction(() => /paste one or more links/.test(document.querySelector('#paneTerm .xterm-rows').innerText));
    await page.keyboard.type('q r ? ');
    await page.waitForTimeout(300);
    assert.match(await page.locator('#paneTerm .xterm-rows').innerText(), /q r \?/);
    await untouched(page, y);
  });
});

test('the keys dialog has a close button that closes it and gives the focus back', async () => {
  await open('/', async (page) => {
    const opener = page.locator('.keybar [data-k="?"]');
    await opener.click();
    await page.locator('dialog#keys[open]').waitFor();
    const close = page.getByRole('button', { name: 'Close' });
    await close.focus();
    assert.ok(await close.evaluate((b) => b === document.activeElement), 'the button takes focus');
    await page.keyboard.press('Enter');
    assert.equal(await page.locator('dialog#keys[open]').count(), 0);
    assert.ok(await opener.evaluate((b) => b === document.activeElement), 'focus is back on the key that opened it');
  });
});
