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
  page.on('request', (r) => /\/lazyaria\.wasm(\?|$)/.test(r.url()) && wasm.push(r.url()));
  if (route) await page.route('**/lazyaria.wasm*', route);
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
    await page.locator('#paneTerm.live').waitFor(); // shown once the program has finished drawing the section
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
    // the TUI's own header, not just any text
    await page.waitForFunction(() => /aria2 restarting/.test(document.querySelector('#paneTerm .xterm-rows').innerText.split('\n')[0]), null, { timeout: 8000 });
    assert.match(await page.locator('#paneTerm .xterm-rows').innerText().then((t) => t.split('\n')[0]), /aria2 restarting/);
    await page.waitForTimeout(400);
    await shot(page, '2-crash-mid');
  });
});

// The release rows are a function of the section: done above it, waiting below, however the page got there.
test('a reload mid-page and a scroll back up leave the right rows done and waiting', async () => {
  await open({}, async (page) => {
    await ready(page);
    const count = async (label) => +((await page.locator('#paneTerm .xterm-rows').innerText()).match(new RegExp(label + ' (\\d+)'))?.[1] ?? -1);
    // straight to crash-safe: the four before it (hero, index, multi-connection, refresh) are finished, the other seven wait
    await jumpTo(page, 'crash-safe.html', 0);
    await settle(page, 'crash-safe.html');
    await until(page, /Finished 4/);
    await until(page, /out-of-the-way\.html/);
    let t = await text(page);
    assert.match(t, /idle\.html/);
    assert.equal(await count('Waiting'), 8);
    assert.equal(await count('Downloading'), 0);
    // back up to refresh: crash-safe is not started again, and only three are finished
    await jumpTo(page, 'refresh.html', 0.45);
    await settle(page, 'refresh.html');
    await until(page, /Finished 3/);
    assert.equal(await count('Waiting'), 8); // crash-safe, the six after it and the roadmap
  });
});

test('Take the wheel: add a download, Esc closes the form inside the TUI, ctrl+] gives the keys back', async () => {
  await open({}, async (page) => {
    await ready(page);
    await jumpTo(page, 'refresh.html', 0.3);
    await settle(page, 'refresh.html');
    const wheel = page.getByRole('button', { name: /take the wheel/i });
    await wheel.click();
    await page.locator('#paneWheel[aria-pressed="true"]').waitFor();
    assert.equal((await page.locator('#paneLive').innerText()).trim(), 'typing ^]');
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
    assert.equal(await page.locator('#paneWheel').getAttribute('aria-pressed'), 'false');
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

// The section chip and the live terminal come from one table: at every progress they say the same.
for (const [file, ps] of [['refresh.html', [0.1, 0.4, 0.65, 0.95]], ['crash-safe.html', [0.1, 0.4, 0.65, 0.95]], ['scripts.html', [0.1, 0.3, 0.95]], ['index.html', [0.1, 0.4, 0.65, 0.95]]]) {
  test(`${file}: the chip matches the live terminal at ${ps.join(', ')}`, async () => {
    await open({}, async (page) => {
      await ready(page);
      for (const f of ps) {
        await jumpTo(page, file, f);
        await settle(page, file);
        await page.waitForFunction(([file, f]) => Math.abs(+document.querySelector('#pane').dataset.progress - f) < 0.02, [file, f]);
        let last;
        const agree = () => page.evaluate((file) => {
          const chip = document.querySelector(`section[data-file="${file}"] .st`).textContent;
          const rows = document.querySelector('#paneTerm .xterm-rows').innerText;
          const head = rows.split('\n')[0];
          const detail = /#\d+ · [^\n│]*· (\d+)%/.exec(rows);
          const out = { chip, head, state: detail?.[0], ok: false };
          if (chip === 'link expired') out.ok = /#\d+ · [^│\n]*link expired/.test(rows); // the selected job's details line
          else if (chip === 'aria2 restarting') out.ok = /aria2 restarting/.test(head);
          else if (chip === '✓ done') out.ok = /· ✓ done/.test(rows);
          else if (chip === 'waiting') out.ok = /queued/.test(rows);
          else { const n = +/(\d+)%/.exec(chip)[1]; out.ok = !!detail && Math.abs(+detail[1] - n) <= 1 && !/link expired|restarting/.test(rows); }
          return out;
        }, file);
        const t0 = Date.now();
        while (Date.now() - t0 < 8000) { last = await agree(); if (last.ok) break; await page.waitForTimeout(100); }
        assert.ok(last.ok, `${file} at ${f}: ${JSON.stringify(last)}`);
      }
    });
  });
}

test('Coming next shows the Waiting tab with the roadmap rows; the end of the page shows the Finished tab', async () => {
  await open({}, async (page) => {
    await ready(page);
    await jumpTo(page, 'roadmap', 0.5);
    await settle(page, 'roadmap');
    await until(page, /scheduler\.html[\s\S]*v0\.5/);
    assert.match(await text(page), /Waiting \d+/);
    assert.match(await text(page), /╭─ Waiting/);
    await shot(page, '5-roadmap');
    await jumpTo(page, 'install.sh', 0.5);
    await settle(page, 'install.sh');
    await until(page, /╭─ Finished/);
    assert.match(await text(page), /Finished 11/);
    await page.waitForTimeout(400);
    await shot(page, '6-install');
  });
});

// The program draws a cursor in a text field; only the visitor typing should see one.
test('the terminal cursor is hidden unless the visitor is typing', async () => {
  await open({}, async (page) => {
    await ready(page);
    await jumpTo(page, 'refresh.html', 0.3);
    await settle(page, 'refresh.html');
    await page.getByRole('button', { name: /take the wheel/i }).click();
    await page.keyboard.press('a'); // the add form has a text field
    await until(page, /paste one or more links/);
    const cursor = () => page.evaluate(() => {
      const el = document.querySelector('#paneTerm .xterm-cursor');
      if (!el) return 'none';
      const c = getComputedStyle(el);
      return c.backgroundColor !== 'rgba(0, 0, 0, 0)' || c.outlineStyle !== 'none' || c.boxShadow !== 'none' ? 'visible' : 'hidden';
    });
    assert.equal(await cursor(), 'visible', 'the cursor shows while typing');
    await page.keyboard.press('Control+]');
    await page.locator('.pane-title span').first().click(); // the pane's own title bar
    await page.evaluate(() => document.querySelector('#paneTerm textarea').focus()); // a focused terminal draws its active cursor
    await page.waitForTimeout(300);
    assert.equal(await page.locator('#paneTerm.on').count(), 0);
    assert.notEqual(await cursor(), 'visible');
  });
});

// Every visible part of the title bar sits on one row: the vertical centres agree (the parts differ in height).
const oneLine = (page) => page.evaluate(() => {
  const bar = document.querySelector('.pane-title');
  const kids = [...bar.children, ...bar.querySelectorAll('.pane-ctl > *')]
    .filter((e) => !e.matches('.tip') && e.getBoundingClientRect().width > 0 && e.getBoundingClientRect().height > 0);
  const tops = kids.map((e) => { const r = e.getBoundingClientRect(); return r.top + r.height / 2; });
  return { spread: Math.max(...tops) - Math.min(...tops), height: bar.offsetHeight };
});
const assertOneLine = async (page, label) => {
  const { spread, height } = await oneLine(page);
  assert.ok(spread <= 3, `${label}: items differ by ${spread}px in vertical centre`);
  assert.ok(height <= 34, `${label}: title bar is ${height}px high`);
};

test('the pane title bar is one line in every state', async () => {
  for (const width of [1024, 1180, 1440]) {
    let release;
    const held = new Promise((r) => (release = r)); // wasm held so the recorded state is seen
    await open({ viewport: { width, height: 900 } }, async (page) => {
      const at = `${width}px`;
      assert.match(await page.locator('#paneLive').innerText(), /rec/);
      await assertOneLine(page, `recorded at ${at}`);
      release();
      await ready(page);
      await jumpTo(page, 'refresh.html', 0.3);
      await settle(page, 'refresh.html');
      await page.locator('#paneWheel:not([hidden])').waitFor();
      await assertOneLine(page, `live at ${at}`);
      await page.locator('#paneWheel').click();
      await page.locator('#paneWheel[aria-pressed="true"]').waitFor();
      await assertOneLine(page, `interactive at ${at}`);
      await page.keyboard.press('q');
      await page.locator('#paneRestart:not([hidden])').waitFor();
      await assertOneLine(page, `stopped at ${at}`);
    }, { route: async (r) => { await held; await r.continue(); } });
  }
});

test('pane tooltips show on hover and keyboard focus', async () => {
  await open({}, async (page) => {
    await ready(page);
    await jumpTo(page, 'refresh.html', 0.3);
    await settle(page, 'refresh.html');
    await page.locator('#paneWheel:not([hidden])').waitFor();
    assert.equal(await page.locator('#tipWheel').isVisible(), false);
    await page.keyboard.press('Tab'); // a key press first, so focus() counts as keyboard focus
    await page.focus('#paneWheel');
    assert.equal(await page.locator('#tipWheel').isVisible(), true);
    await page.locator('#paneReplay').hover();
    assert.equal(await page.locator('#tipReplay').isVisible(), true);
  });
});

test('the pane bar shows how much of the page has arrived', async () => {
  await open({}, async (page) => {
    const width = () => page.locator('#paneBar').evaluate((e) => e.style.width);
    assert.equal(await width(), '0%');
    await page.evaluate(() => scrollTo(0, document.body.scrollHeight));
    await page.waitForFunction(() => parseFloat(document.querySelector('#paneBar').style.width) >= 99);
    assert.ok(parseFloat(await width()) >= 99);
  });
});

test('the pane title bar is one line with JavaScript off', async () => {
  for (const width of [390, 800, 1280]) {
    await open({ javaScriptEnabled: false, viewport: { width, height: 900 } }, async (page) => {
      await assertOneLine(page, `no script at ${width}px`);
    });
  }
});
