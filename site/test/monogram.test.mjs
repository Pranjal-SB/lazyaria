import { test } from 'node:test';
import assert from 'node:assert/strict';
import { extract } from '../scripts/monogram.mjs';
import { GLYPHS } from '../src/data/monogram.mjs';
import { monogramSVG, pieces } from '../src/lib/monogram.mjs';

test('the committed outlines match the font', () => {
  assert.deepEqual(extract(), GLYPHS);
  const { minX, minY, maxX, maxY } = GLYPHS.l;
  assert.deepEqual([minX, minY, maxX, maxY], [27, 0, 559, 730]);
});

test('small icons are solid cells with a caret and no text; large ones are patterned', () => {
  const small = monogramSVG(32);
  assert.ok(small.includes('class="caret"'));
  assert.ok(!small.includes('<text'));
  assert.ok(!small.includes('<pattern'));
  assert.ok(monogramSVG(180).includes('<pattern'));
});

test('the caret goes when the download is done', () => {
  assert.ok(!monogramSVG(32, 1).includes('class="caret"'));
  assert.ok(monogramSVG(32, 0).includes('class="caret"'));
});

test('done pieces never decrease with progress, and all are done at 1', () => {
  let last = 0;
  for (let i = 0; i <= 100; i++) {
    const { done } = pieces(32, i / 100);
    assert.ok(done >= last, `p=${i / 100}`);
    last = done;
  }
  const { n, done, now } = pieces(32, 1);
  assert.deepEqual({ done, now }, { done: n, now: 0 });
});
