// Writes the favicon and touch icon files into public/. Needs CHROMIUM.
import { writeFileSync } from 'node:fs';
import { chromium } from 'playwright-core';
import { monogramSVG } from '../src/lib/monogram.mjs';

const pub = new URL('../public/', import.meta.url);
writeFileSync(new URL('favicon.svg', pub), monogramSVG(32));

const browser = await chromium.launch({ executablePath: process.env.CHROMIUM });
try {
  for (const [name, size] of [['favicon-16.png', 16], ['favicon-32.png', 32], ['apple-touch-icon.png', 180]]) {
    const page = await browser.newPage({ viewport: { width: size, height: size }, deviceScaleFactor: 1 });
    await page.setContent(`<body style="margin:0">${monogramSVG(size)}</body>`);
    writeFileSync(new URL(name, pub), await page.screenshot({ omitBackground: true }));
    await page.close();
  }
} finally {
  await browser.close();
}
