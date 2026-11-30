import { test } from 'node:test';
import assert from 'node:assert/strict';
import { render, INSTALL } from '../scripts/ansi-art.mjs';

const visible = (l) => l.replace(/\x1b\[[0-9;]*m/g, '');

test('art is deterministic, narrow and small', () => {
  const a = render();
  assert.equal(a, render());
  assert.ok(Buffer.byteLength(a) < 4096, `${Buffer.byteLength(a)} bytes`);
  for (const l of a.split('\n')) assert.ok([...visible(l)].length <= 80, l);
});

test('art uses 16 colours only, ends with a reset and has the install line', () => {
  const a = render();
  assert.ok(!/\x1b\[(38|48);/.test(a), 'no 256 or truecolour');
  assert.ok(a.split('\n').includes(`install: ${INSTALL}`), 'exact install line');
  assert.equal(a.split(INSTALL).length, 2, 'once');
  assert.ok(!a.includes('laria https'), 'no typed command');
  assert.ok(a.trimEnd().endsWith('\x1b[0m'));
  assert.ok(visible(a).includes('A download manager'));
});
