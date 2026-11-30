import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const site = join(dirname(fileURLToPath(import.meta.url)), '..');
const features = JSON.parse(readFileSync(join(site, 'src/data/features.json'), 'utf8'));
const beats = JSON.parse(readFileSync(join(site, 'src/data/beats.json'), 'utf8')).beats;
const body = (f) =>
  readFileSync(join(site, 'src/content/features', f.file.replace(/\.html$/, '.md')), 'utf8')
    .replace(/^---\n[\s\S]*?\n---\n/, '')
    .trim();

test('files and orders are unique, beats and statuses allowed', () => {
  assert.equal(new Set(features.map((f) => f.file)).size, features.length);
  assert.equal(new Set(features.map((f) => f.order)).size, features.length);
  for (const f of features) {
    assert.ok(f.beat in beats, f.file);
    assert.ok(['released', 'waiting'].includes(f.status), f.file);
    assert.ok(f.size > 0 && f.title && f.milestone, f.file);
  }
});

test('waiting entries have no docs link', () => {
  for (const f of features) if (f.status === 'waiting') assert.equal(f.docs, '', f.file);
});

test('every entry has a body of the right length without banned words', () => {
  for (const f of features) {
    const text = body(f);
    const n = text.split(/(?<=[.!?])\s+/).filter(Boolean).length;
    if (f.status === 'released') assert.ok(n >= 2 && n <= 3, `${f.file}: ${n} sentences`);
    else assert.equal(n, 1, `${f.file}: ${n} sentences`);
    for (const bad of ['fastest', 'faster than', 'blazing', 'never overwrites', '!', '—']) {
      assert.ok(!text.toLowerCase().includes(bad), `${f.file} contains ${bad}`);
    }
  }
});
