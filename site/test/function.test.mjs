import { test } from 'node:test';
import assert from 'node:assert/strict';
import { onRequest } from '../functions/_middleware.js';
import { ORIGIN } from '../src/data/site.mjs';
import { render, INSTALL } from '../scripts/ansi-art.mjs';

const art = render();
const ctx = (path, ua, method = 'GET') => ({
  request: new Request(ORIGIN + path, { method, headers: ua ? { 'User-Agent': ua } : {} }),
  env: { ASSETS: { fetch: async (u) => (new URL(u).pathname === '/art.ansi' ? new Response(art) : new Response('no', { status: 404 })) } },
  next: async () => 'NEXT',
});

for (const ua of ['curl/8.5.0', 'Wget/1.21.4']) {
  test(`${ua} on / gets the art and the install line`, async () => {
    const res = await onRequest(ctx('/', ua));
    assert.equal(res.headers.get('Content-Type'), 'text/plain; charset=utf-8');
    const body = await res.text();
    assert.ok(body.includes('\x1b[90m·'));
    assert.equal(body.split(INSTALL).length, 2, 'install line once');
  });
}

test('HEAD gets the headers and no body; the art varies on User-Agent', async () => {
  const res = await onRequest(ctx('/', 'curl/8', 'HEAD'));
  assert.equal(res.headers.get('Content-Type'), 'text/plain; charset=utf-8');
  assert.equal(res.headers.get('Vary'), 'User-Agent');
  assert.equal(await res.text(), '');
  assert.equal((await onRequest(ctx('/', 'curl/8'))).headers.get('Vary'), 'User-Agent');
});

test('install line is added when the art lacks it', async () => {
  const c = ctx('/', 'curl/8');
  c.env.ASSETS.fetch = async () => new Response('art\n');
  assert.equal(await (await onRequest(c)).text(), `art\ninstall: ${INSTALL}\n`);
});

test('a browser gets the site', async () => {
  assert.equal(await onRequest(ctx('/', 'Mozilla/5.0 Firefox/130')), 'NEXT');
  assert.equal(await onRequest(ctx('/', '')), 'NEXT');
});

test('the browser response for / varies on User-Agent', async () => {
  const c = ctx('/', 'Mozilla/5.0');
  c.next = async () => new Response('<html>', { headers: { Vary: 'Accept-Encoding' } });
  const res = await onRequest(c);
  assert.equal(await res.text(), '<html>');
  assert.equal(res.headers.get('Vary'), 'Accept-Encoding, User-Agent');
});

test('curl on other paths and methods passes through', async () => {
  assert.equal(await onRequest(ctx('/docs/', 'curl/8')), 'NEXT');
  assert.equal(await onRequest(ctx('/install.sh', 'curl/8')), 'NEXT');
  assert.equal(await onRequest(ctx('/', 'curl/8', 'POST')), 'NEXT');
});

test('a missing art file falls through to the site', async () => {
  const c = ctx('/', 'curl/8');
  c.env.ASSETS.fetch = async () => new Response('', { status: 404 });
  assert.equal(await onRequest(c), 'NEXT');
});
