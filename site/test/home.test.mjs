import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { readFileSync, existsSync, statSync } from 'node:fs';
import { join, dirname, extname } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from 'playwright-core';
import { requireDist } from './require-dist.mjs';

const site = join(dirname(fileURLToPath(import.meta.url)), '..');
const dist = join(site, 'dist');
const features = JSON.parse(readFileSync(join(site, 'src/data/features.json'), 'utf8'));
const released = features.filter((f) => f.status === 'released').sort((a, b) => a.order - b.order);
const waiting = features.filter((f) => f.status === 'waiting');
import { INSTALL } from '../src/data/site.mjs';
import { pieces, monogramSVG } from '../src/lib/monogram.mjs';
const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css', '.json': 'application/json', '.woff2': 'font/woff2', '.svg': 'image/svg+xml' };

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
  base = `http://127.0.0.1:${server.address().port}/`;
  browser = await chromium.launch({ executablePath: process.env.CHROMIUM || undefined, args: ['--no-sandbox'] });
});
after(async () => { await browser?.close(); server?.close(); });

// Opens the page and collects console errors and page errors.
async function open(opts = {}, fn) {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 }, ...opts });
  const page = await ctx.newPage();
  const errors = [];
  page.on('console', (m) => m.type() === 'error' && errors.push(m.text()));
  page.on('pageerror', (e) => errors.push(String(e)));
  await page.goto(base);
  try { await fn(page, ctx); } finally { await ctx.close(); }
  assert.deepEqual(errors, []);
}

test('without JavaScript the headline, every feature and the install command are visible', async () => {
  await open({ javaScriptEnabled: false }, async (page) => {
    await page.locator('h1').waitFor({ state: 'visible' });
    assert.match(await page.locator('h1').innerText(), /A download manager\s+for the terminal\./);
    assert.notEqual(await page.locator('h1').evaluate((e) => getComputedStyle(e).color), 'rgba(0, 0, 0, 0)');
    for (const f of released) {
      const sec = page.locator(`section[data-file="${f.file}"]`);
      await sec.locator('h2').waitFor({ state: 'visible' });
      assert.equal((await sec.locator('h2').innerText()).trim(), f.title);
      assert.ok((await sec.locator('.body').innerText()).trim().length > 40, f.file);
    }
    assert.ok(await page.getByText(INSTALL).first().isVisible());
    assert.ok(await page.locator('#pane [data-key="index.html@s1"]').isVisible());
  });
});

async function checkSections(page, chipText) {
  for (const [i, f] of released.entries()) {
    const sec = page.locator(`section[data-file="${f.file}"]`);
    assert.equal((await sec.locator('.rule .no').innerText()).trim(), String(i + 2).padStart(2, '0'));
    assert.equal((await sec.locator('.rule .fn').innerText()).trim(), f.file);
    assert.equal(await sec.locator('.rule .st').count(), 1, f.file);
    if (chipText) assert.equal((await sec.locator('.rule .st').innerText()).trim(), '✓ ' + f.milestone, f.file);
    const words = (await sec.locator('.body').innerText()).split(/\s+/).filter(Boolean).length;
    assert.ok(words >= 15 && words <= 25, `${f.file}: ${words} words`);
    if (f.cmd) assert.equal((await sec.locator('.fcmd').innerText()).trim(), '$ ' + f.cmd, f.file);
    else assert.equal(await sec.locator('.fcmd').count(), 0, f.file);
    assert.equal(await sec.locator('.more a').getAttribute('href'), f.docs, f.file);
  }
}

test('feature sections: rule label, short body, command, docs link', async () => {
  await open({ javaScriptEnabled: false }, (page) => checkSections(page, true));
  await open({}, (page) => checkSections(page, false));
});

// Counts light pixels of the hero canvas inside the h1's box (headline pieces are the only ones there).
const headlinePieces = (page) => page.evaluate(() => {
  const cv = document.getElementById('field'), h = document.getElementById('h1').getBoundingClientRect(), hr = cv.getBoundingClientRect();
  const k = cv.width / hr.width, d = cv.getContext('2d').getImageData(Math.round((h.left - hr.left) * k), Math.round((h.top - hr.top) * k), Math.round(h.width * k), Math.round(h.height * k)).data;
  let n = 0;
  for (let i = 0; i < d.length; i += 4) if (d[i] > 200 && d[i + 1] > 200 && d[i + 2] > 200) n++;
  return n;
});

test('the headline stays as pieces after the fill; the real text is in the page but unseen', async () => {
  await open({}, async (page) => {
    await page.waitForSelector('h1.formed', { timeout: 30000 });
    await page.waitForTimeout(1500);
    const n = await headlinePieces(page);
    assert.ok(n > 5000, `headline pieces drawn after settling: ${n}`);
    assert.match(await page.locator('h1').textContent(), /A download manager\s+for the terminal\./);
    assert.equal(await page.locator('h1').evaluate((e) => getComputedStyle(e).color), 'rgba(0, 0, 0, 0)');
    await page.waitForTimeout(8500); // the no-art fallback must not bring the font text back
    assert.equal(await page.locator('h1').evaluate((e) => getComputedStyle(e).color), 'rgba(0, 0, 0, 0)');
    assert.ok((await headlinePieces(page)) > 5000);
  });
});

test('the real headline text shows when the canvas readback is blank', async () => {
  const stub = () => { CanvasRenderingContext2D.prototype.getImageData = function (x, y, w, h) { return new ImageData(w, h); }; };
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await ctx.addInitScript(stub);
  const page = await ctx.newPage();
  await page.goto(base);
  await page.waitForTimeout(1500);
  assert.notEqual(await page.locator('h1').evaluate((e) => getComputedStyle(e).color), 'rgba(0, 0, 0, 0)');
  await ctx.close();
});

test('the real headline text shows after 8 s when animation frames never run', async () => {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  await ctx.addInitScript(() => { window.requestAnimationFrame = () => 0; });
  const page = await ctx.newPage();
  await page.goto(base);
  await page.waitForTimeout(9000);
  assert.notEqual(await page.locator('h1').evaluate((e) => getComputedStyle(e).color), 'rgba(0, 0, 0, 0)');
  await ctx.close();
});

test('on phones the headline wraps onto four lines that fit the screen', async () => {
  for (const w of [320, 375, 430, 599]) {
    await open({ viewport: { width: w, height: 800 } }, async (page) => {
      await page.waitForSelector('h1.formed', { timeout: 30000 });
      const tops = await page.locator('h1 .w').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().top)));
      assert.equal(new Set(tops).size, 4, `${w}: ${tops}`);
      assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), String(w));
      assert.ok((await headlinePieces(page)) > 1500, String(w));
    });
  }
  await open({ viewport: { width: 1440, height: 900 } }, async (page) => {
    const tops = await page.locator('h1 .w').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().top)));
    assert.equal(new Set(tops).size, 2);
  });
});

test('the pointer glow fades on its own and the draw loop settles', async () => {
  await open({}, async (page) => {
    await page.waitForSelector('h1.formed', { timeout: 30000 });
    await page.waitForTimeout(1000);
    await page.evaluate(() => { window.__raf = 0; const raf = window.requestAnimationFrame.bind(window); window.requestAnimationFrame = (cb) => { window.__raf++; return raf(cb); }; });
    for (let i = 0; i < 10; i++) { await page.mouse.move(900 + i * 20, 300 + i * 5); await page.waitForTimeout(30); }
    assert.ok(await page.evaluate(() => window.__raf) > 0, 'moving lights the glow');
    await page.waitForTimeout(1500);
    await page.evaluate(() => { window.__raf = 0; });
    await page.waitForTimeout(500);
    assert.equal(await page.evaluate(() => window.__raf), 0);
  });
});

// Violet pieces (the pointer glow, the pieces a download is still taking) have far more blue than green; the headline's resting look has none.
const headlineViolet = (page) => page.evaluate(() => {
  const cv = document.getElementById('field'), h = document.getElementById('h1').getBoundingClientRect(), hr = cv.getBoundingClientRect();
  const k = cv.width / hr.width, d = cv.getContext('2d').getImageData(Math.round((h.left - hr.left) * k), Math.round((h.top - hr.top) * k), Math.round(h.width * k), Math.round(h.height * k)).data;
  let n = 0;
  for (let i = 0; i < d.length; i += 4) if (d[i + 3] && d[i + 2] - d[i + 1] > 40) n++;
  return n;
});

test('the pointer glow clears over the headline too, at fractional display scales as well', async () => {
  for (const deviceScaleFactor of [1, 1.5]) {
    await open({ deviceScaleFactor }, async (page) => {
      await page.waitForSelector('h1.formed', { timeout: 30000 });
      await page.waitForTimeout(1000);
      assert.equal(await headlineViolet(page), 0, `${deviceScaleFactor}x: violet left over from the fill`);
      await page.evaluate(() => { window.__raf = 0; const raf = window.requestAnimationFrame.bind(window); window.requestAnimationFrame = (cb) => { window.__raf++; return raf(cb); }; });
      const h = await page.locator('h1').boundingBox();
      for (let i = 0; i < 120; i++) { await page.mouse.move(h.x + 40 + i * 9, h.y + 40 + (i % 9) * 10); await page.waitForTimeout(12); }
      assert.ok(await headlineViolet(page) > 0, 'the glow shows over the headline while the pointer moves');
      await page.waitForTimeout(2000);
      assert.equal(await headlineViolet(page), 0, `${deviceScaleFactor}x: glow cells still lit in the headline`);
      await page.evaluate(() => { window.__raf = 0; });
      await page.waitForTimeout(500);
      assert.equal(await page.evaluate(() => window.__raf), 0, 'the draw loop settled');
    });
  }
});

test('the headline pieces are drawn at once with reduced motion', async () => {
  await open({ reducedMotion: 'reduce' }, async (page) => {
    await page.waitForSelector('h1.formed');
    assert.ok((await headlinePieces(page)) > 5000);
  });
});

test('reduced motion: no animation frames, finished hero, last-stretch frame of the section in view', async () => {
  await open({ reducedMotion: 'reduce' }, async (page) => {
    await page.addInitScript(() => {
      window.__raf = 0;
      const raf = window.requestAnimationFrame.bind(window);
      window.requestAnimationFrame = (cb) => { window.__raf++; return raf(cb); };
    });
    await page.reload();
    await page.waitForTimeout(2000);
    assert.equal(await page.evaluate(() => window.__raf), 0);
    assert.ok(await page.locator('h1.formed').count());
    assert.equal(await page.locator('#pane').getAttribute('data-frame'), 'hero.webp@1');
    await page.locator('section[data-file="refresh.html"]').scrollIntoViewIfNeeded();
    await page.mouse.wheel(0, 300);
    await page.waitForFunction(() => document.querySelector('#pane').dataset.file === 'refresh.html');
    assert.equal(await page.locator('#pane').getAttribute('data-frame'), 'refresh.html@s3');
    assert.ok(await page.locator('#pane [data-key="refresh.html@s3"]').isVisible());
    assert.equal(await page.evaluate(() => window.__raf), 0);
  });
});

test('headings are Azeret Mono, body is Hanken Grotesk, code stays JetBrains Mono, on home and docs', async () => {
  await open({}, async (page, ctx) => {
    const fontOf = (pg) => (sel) => pg.locator(sel).first().evaluate((e) => {
      const c = getComputedStyle(e);
      return { fontFamily: c.fontFamily, fontWeight: c.fontWeight, letterSpacing: c.letterSpacing, fontSize: c.fontSize };
    });
    const font = fontOf(page);
    await page.evaluate(() => document.fonts.ready);
    assert.equal(await page.evaluate(() => document.fonts.check('500 40px "Azeret Mono Variable"')), true);
    assert.equal(await page.evaluate(() => document.fonts.check('400 17px "Hanken Grotesk Variable"')), true);
    assert.ok((await font('h1')).fontFamily.startsWith('"Azeret Mono Variable"'));
    const h2 = await font('section[data-file="refresh.html"] h2');
    assert.ok(h2.fontFamily.startsWith('"Azeret Mono Variable"'));
    assert.equal(h2.fontWeight, '500');
    assert.ok(Math.abs(parseFloat(h2.letterSpacing) / parseFloat(h2.fontSize) + 0.035) < 0.002, h2.letterSpacing);
    assert.ok((await font('body')).fontFamily.startsWith('"Hanken Grotesk Variable"'));
    assert.ok((await font('.install code')).fontFamily.startsWith('"JetBrains Mono"'));
    await page.goto(base + 'docs/');
    const dfont = fontOf(page);
    const d1 = await dfont('h1');
    assert.ok(d1.fontFamily.startsWith('"Azeret Mono Variable"'));
    assert.equal(d1.fontWeight, '500');
    assert.ok((await dfont('body')).fontFamily.startsWith('"Hanken Grotesk Variable"'));
  });
});

test('the pane follows the scroll through the section frames', async () => {
  await open({}, async (page) => {
    const sec = page.locator('section[data-file="crash-safe.html"]');
    const box = await sec.evaluate((e) => ({ top: e.getBoundingClientRect().top + scrollY, h: e.offsetHeight }));
    for (const [f, frame] of [[0.05, '@s0'], [0.4, '@s1'], [0.6, '@s2'], [0.95, '@s3'], [0.4, '@s1']]) {
      await page.evaluate((y) => scrollTo(0, y), box.top - 900 * 0.7 + box.h * f);
      await page.waitForFunction((k) => document.querySelector('#pane').dataset.frame === k, 'crash-safe.html' + frame);
      assert.ok(await page.locator(`#pane [data-key="crash-safe.html${frame}"]`).isVisible());
    }
  });
});

test('pane:progress events carry the file and progress', async () => {
  await open({}, async (page) => {
    await page.evaluate(() => { window.__ev = []; addEventListener('pane:progress', (e) => window.__ev.push(e.detail)); });
    await page.mouse.wheel(0, 1600);
    await page.waitForFunction(() => window.__ev.length > 0, undefined, { timeout: 5000 });
    const ev = await page.evaluate(() => window.__ev);
    assert.ok(ev.length > 0);
    assert.ok(ev.every((e) => typeof e.file === 'string' && e.p >= 0 && e.p <= 1));
  });
});

for (const W of [400, 375, 320]) test(`${W} px: no horizontal scroll, strip hidden over the hero and shown mid-page`, async () => {
  await open({ viewport: { width: W, height: 800 }, hasTouch: true }, async (page) => {
    const w = () => page.evaluate(() => document.documentElement.scrollWidth);
    assert.equal(await w(), W);
    await page.waitForTimeout(500);
    assert.equal(await page.locator('#strip').isVisible() && (await page.locator('#strip').boundingBox()).y < 800, false);
    await page.evaluate(() => scrollTo(0, document.body.scrollHeight / 2));
    await page.waitForTimeout(600);
    assert.equal(await w(), W);
    const b = await page.locator('#strip').boundingBox();
    assert.ok(b && b.y + b.height <= 800 && b.y > 600, JSON.stringify(b));
    assert.match(await page.locator('#strip').innerText(), /\.html/);
  });
});

test('key a copies the install command and shows the toast; typing in an input is left alone', async () => {
  await open({ permissions: ['clipboard-read', 'clipboard-write'] }, async (page) => {
    await page.keyboard.press('a');
    await page.waitForFunction(() => document.querySelector('#toast').textContent.length > 0);
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), INSTALL);
    assert.match(await page.locator('#toast').innerText(), /Copied/);
    await page.evaluate(() => { document.querySelector('#toast').textContent = ''; const i = document.createElement('input'); i.id = 't'; document.body.prepend(i); i.focus({ preventScroll: true }); });
    await page.keyboard.type('a r q');
    assert.equal(await page.locator('#toast').innerText(), '');
    assert.equal(await page.evaluate(() => scrollY), 0);
    assert.equal(await page.inputValue('#t'), 'a r q');
  });
});

test('Coming next lists every waiting feature with its milestone', async () => {
  await open({}, async (page) => {
    const text = await page.locator('#coming-next').innerText();
    for (const f of waiting) {
      assert.ok(text.includes(f.title), f.title);
      assert.ok(text.includes(f.milestone), f.milestone);
    }
    assert.equal(await page.locator('#coming-next li').count(), waiting.length);
  });
});

// Exactly one frame is unhidden; isVisible would ignore the pane's overflow clipping.
const unhidden = (page) => page.evaluate(() => [...document.querySelectorAll('#pane .fr:not([hidden])')].map((f) => f.dataset.key));
const jumpTo = (page, file, f) => page.evaluate(([file, f]) => {
  const s = document.querySelector(`section[data-file="${file}"]`).getBoundingClientRect();
  scrollTo(0, s.top + scrollY - innerHeight * 0.7 + s.height * f);
}, [file, f]);

test('jumping straight into a section leaves exactly one frame, the right one', async () => {
  await open({}, async (page) => {
    await jumpTo(page, 'refresh.html', 0.5);
    await page.waitForFunction(() => document.querySelector('#pane').dataset.file === 'refresh.html');
    assert.deepEqual(await unhidden(page), ['refresh.html@s1']);
    assert.match(await page.locator('#hEta').innerText(), /link expired/);
    assert.doesNotMatch(await page.locator('#hEng').getAttribute('class'), /bad|warn/); // the engine is fine
  });
});

test('reduced motion: a jump shows one final frame and the end state in chips and header', async () => {
  await open({ reducedMotion: 'reduce' }, async (page) => {
    await jumpTo(page, 'refresh.html', 0.5);
    await page.waitForFunction(() => document.querySelector('#pane').dataset.file === 'refresh.html');
    assert.deepEqual(await unhidden(page), ['refresh.html@s3']);
    assert.doesNotMatch(await page.locator('#hEta').innerText(), /expired/);
    assert.match(await page.locator('section[data-file="refresh.html"] .st').innerText(), /done/);
  });
});

for (const W of [400, 375, 320]) test(`${W} px: the crash beat keeps the page within the width and Docs in the header`, async () => {
  await open({ viewport: { width: W, height: 800 }, hasTouch: true }, async (page) => {
    await jumpTo(page, 'crash-safe.html', 0.4);
    await page.waitForFunction(() => document.querySelector('#pane').dataset.file === 'crash-safe.html');
    assert.match(await page.locator('#hEng').innerText(), /restarting/);
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), W);
    assert.ok(await page.locator('.top nav a[href="/docs/"]').isVisible());
    assert.ok(await page.evaluate((W) => document.querySelector('h1').getBoundingClientRect().right <= W, W));
    const eng = await page.locator('#hEng').boundingBox(), nav = await page.locator('.top nav').boundingBox();
    assert.ok(eng.x + eng.width <= nav.x && nav.x + nav.width <= W, JSON.stringify({ eng, nav }));
  });
});

test('the install box copies the one-line command and turns into a check', async () => {
  await open({ permissions: ['clipboard-read', 'clipboard-write'] }, async (page) => {
    assert.equal(await page.locator('#hero .install code').evaluate((c) => c.textContent), INSTALL);
    const btn = page.locator('#hero [data-copy]');
    assert.equal(await btn.getAttribute('aria-label'), 'Copy install command');
    assert.equal((await btn.evaluate((b) => b.innerText)).trim(), '');
    await btn.click();
    await page.waitForFunction(() => document.querySelector('#hero [data-copy]').classList.contains('done'));
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), INSTALL);
    assert.equal(await btn.getAttribute('aria-label'), 'Copied');
    assert.match(await page.locator('#toast').innerText(), /Copied/);
    await page.waitForTimeout(1900);
    assert.equal(await btn.getAttribute('aria-label'), 'Copy install command');
    assert.equal(await btn.evaluate((b) => b.classList.contains('done')), false);
    await page.evaluate(() => navigator.clipboard.writeText('x'));
    await page.locator('#install [data-copy]').click();
    await page.waitForFunction(() => document.querySelector('#install [data-copy]').classList.contains('done'));
    assert.equal(await page.evaluate(() => navigator.clipboard.readText()), INSTALL);
  });
});

test('clipboard refused: the fallback selects exactly the command', async () => {
  await open({}, async (page) => {
    await page.addInitScript(() => { navigator.clipboard.writeText = () => Promise.reject(new Error('no')); });
    await page.reload();
    await page.locator('#hero [data-copy]').click();
    await page.waitForFunction(() => document.querySelector('#toast').textContent.length > 0);
    assert.equal(await page.evaluate(() => getSelection().toString()), INSTALL);
    assert.match(await page.locator('#toast').innerText(), /Selected/);
  });
});

test('the command never clips', async () => {
  for (const [width, height, hasTouch] of [[1440, 900, false], [520, 800, false], [375, 800, true], [320, 700, true]]) {
    await open({ viewport: { width, height }, hasTouch }, async (page) => {
      for (const sel of ['#hero .install', '#install .install']) {
        await page.locator(sel).scrollIntoViewIfNeeded();
        const m = await page.locator(sel).evaluate((box) => {
          const code = box.querySelector('code');
          const cs = getComputedStyle(code);
                    return {
            clipped: code.scrollWidth > code.clientWidth,
            right: box.getBoundingClientRect().right,
            vw: innerWidth,
            ratio: code.clientHeight - parseFloat(cs.paddingTop) - parseFloat(cs.paddingBottom),
            lh: parseFloat(cs.lineHeight),
          };
        });
        const tag = `${width} ${sel} ${JSON.stringify(m)}`;
        assert.equal(m.clipped, false, tag);
        assert.ok(m.right <= m.vw, tag);
        if (width === 1440 && sel.startsWith('#hero')) assert.ok(m.ratio < m.lh * 1.6, tag);
        // too narrow for one line: it wraps instead of scrolling
        if (width === 520) assert.ok(m.ratio > m.lh * 1.6, tag);
      }
    });
  }
});

const fav = (page) => page.evaluate(() => decodeURIComponent(document.getElementById('favicon').href));
const inkCount = (svg) => svg.split('fill="#f4f1f8"').length - 1;

test('the favicon downloads the page as you scroll', async () => {
  await open({}, async (page) => {
    await page.waitForFunction(() => document.getElementById('favicon').href.startsWith('data:image/svg+xml'));
    assert.match(await fav(page), /class="caret"/);
    await page.evaluate(() => {
      window.__fav = 0;
      new MutationObserver((m) => { window.__fav += m.length; }).observe(document.getElementById('favicon'), { attributes: true });
    });
    for (let i = 1; i <= 300; i++) {
      await page.evaluate((f) => { const d = document.documentElement; scrollTo(0, f * (d.scrollHeight - innerHeight)); }, i / 300);
      await page.waitForTimeout(16);
    }
    await page.waitForTimeout(100);
    const n = await page.evaluate(() => window.__fav);
    assert.ok(n >= 4 && n <= pieces(32, 0).n + 1, `${n} changes`);
    assert.doesNotMatch(await fav(page), /class="caret"/);
  });
});

test('arriving at #install, the favicon is already filled', async () => {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  try {
    const page = await ctx.newPage();
    await page.goto(base + '#install');
    const half = inkCount(monogramSVG(32, 0.5));
    await page.waitForFunction((half) => decodeURIComponent(document.getElementById('favicon').href).split('fill="#f4f1f8"').length - 1 > half, half, { timeout: 5000 });
    assert.ok(inkCount(await fav(page)) > half);
  } finally { await ctx.close(); }
});

test('the live favicon is the only icon link; reduced motion keeps the PNG links', async () => {
  await open({}, async (page) => {
    await page.waitForFunction(() => document.getElementById('favicon').href.startsWith('data:'));
    assert.equal(await page.locator('head link[rel~="icon"]').count(), 1);
    assert.equal(await page.locator('head link#favicon').count(), 1);
  });
  await open({ reducedMotion: 'reduce' }, async (page) => {
    assert.ok(await page.locator('head link[rel~="icon"]').count() >= 3);
  });
});

test('reduced motion: the favicon stays static', async () => {
  await open({ reducedMotion: 'reduce' }, async (page) => {
    await page.evaluate(() => scrollTo(0, document.documentElement.scrollHeight));
    await page.waitForTimeout(300);
    assert.equal(await page.locator('#favicon').getAttribute('href'), '/favicon.svg');
  });
});

test('the wordmark is a link named lazyaria to the top', async () => {
  await open({}, async (page) => {
    const link = page.locator('.top').getByRole('link', { name: 'lazyaria', exact: true });
    assert.equal(await link.count(), 1);
    assert.equal(await link.getAttribute('href'), '#hero');
    await page.waitForSelector('.brand.drawn');
    assert.ok(await page.locator('#wm').isVisible());
    assert.ok((await page.locator('#wm').boundingBox()).width > 60);
    assert.equal(await page.locator('#brand').getAttribute('data-wm'), 'stalled');
  });
  await open({ javaScriptEnabled: false }, async (page) => {
    const link = page.locator('.top').getByRole('link', { name: 'lazyaria', exact: true });
    assert.equal((await link.innerText()).trim(), 'lazyaria');
    assert.ok(!(await page.locator('#wm').isVisible()));
  });
});

test('hover and focus complete the word; leaving restores the stall', async () => {
  await open({}, async (page) => {
    await page.waitForSelector('.brand.drawn');
    const wm = () => page.locator('#brand').getAttribute('data-wm');
    await page.hover('#brand');
    await page.waitForFunction(() => document.getElementById('brand').dataset.wm === 'done', null, { timeout: 2000 });
    await page.mouse.move(700, 600);
    assert.equal(await wm(), 'stalled');
    for (let i = 0; i < 20 && !(await page.evaluate(() => document.activeElement.id === 'brand')); i++) await page.keyboard.press('Tab');
    await page.waitForFunction(() => document.getElementById('brand').dataset.wm === 'done', null, { timeout: 2000 });
    await page.keyboard.press('Tab');
    assert.equal(await wm(), 'stalled');
  });
});

test('the caret blinks; with reduced motion it holds still and hover is instant', async () => {
  const snap = (page) => page.evaluate(() => document.getElementById('wm').toDataURL());
  await open({}, async (page) => {
    await page.waitForSelector('.brand.drawn');
    // Sample only once the arrival is over, so a change can only come from the blink.
    await page.waitForFunction(() => document.getElementById('brand').dataset.wm === 'stalled', null, { timeout: 5000 });
    const seen = new Set();
    for (let i = 0; i < 15; i++) { seen.add(await snap(page)); await page.waitForTimeout(100); }
    assert.ok(seen.size >= 2, `distinct snapshots: ${seen.size}`);
  });
  await open({ reducedMotion: 'reduce' }, async (page) => {
    await page.waitForSelector('.brand.drawn');
    const a = await snap(page);
    await page.waitForTimeout(1300);
    assert.equal(await snap(page), a);
    await page.hover('#brand');
    assert.equal(await page.evaluate(() => document.getElementById('brand').dataset.wm), 'done');
  });
});

test('hovering the wordmark before its font loads is harmless and completes once it arrives', async () => {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 900 } });
  const page = await ctx.newPage();
  const errors = [];
  page.on('pageerror', (e) => errors.push(String(e)));
  await page.route('**/JetBrainsMono-Bold.woff2', async (route) => { await new Promise((r) => setTimeout(r, 2000)); await route.continue(); });
  try {
    await page.goto(base, { waitUntil: 'commit' });
    await page.waitForSelector('#brand');
    await page.hover('#brand');
    assert.ok(!(await page.locator('.brand.drawn').count()));
    await page.waitForSelector('.brand.drawn', { timeout: 6000 });
    await page.waitForFunction(() => document.getElementById('brand').dataset.wm === 'done', null, { timeout: 2000 });
    assert.deepEqual(errors, []);
  } finally { await ctx.close(); }
});

test('waiting chips are not the done colour, done chips are, with and without scripts', async () => {
  const chip = (page, file) => page.locator(`section[data-file="${file}"] .st`);
  const col = (page, file) => chip(page, file).evaluate((e) => getComputedStyle(e).color);
  const doneColor = (page) => page.evaluate(() => { const d = document.createElement('i'); d.style.color = 'var(--done)'; document.body.append(d); return getComputedStyle(d).color; });
  const last = released.at(-1).file;
  await open({}, async (page) => {
    const done = await doneColor(page);
    assert.equal((await chip(page, last).innerText()).trim(), 'waiting');
    assert.notEqual(await col(page, last), done);
    await jumpTo(page, last, 0.9);
    await page.waitForFunction((f) => /done/.test(document.querySelector(`section[data-file="${f}"] .st`).textContent), last);
    assert.equal(await col(page, last), done);
  });
  await open({ javaScriptEnabled: false }, async (page) => {
    assert.equal(await col(page, last), await doneColor(page));
  });
});

for (const rm of [undefined, 'reduce']) test(`the scripts chip waits until its section is reached${rm ? ' (reduced motion)' : ''}`, async () => {
  await open(rm ? { reducedMotion: rm } : {}, async (page) => {
    const st = () => page.locator('section[data-file="scripts.html"] .st').innerText();
    assert.equal(await st(), 'waiting');
    if (rm) return;
    await jumpTo(page, 'refresh.html', 0.5);
    await page.waitForFunction(() => document.querySelector('#pane').dataset.file === 'refresh.html');
    assert.equal(await st(), 'waiting');
    await jumpTo(page, 'scripts.html', 0.5);
    await page.waitForFunction(() => document.querySelector('#pane').dataset.file === 'scripts.html');
    assert.match(await st(), /done/);
  });
});
