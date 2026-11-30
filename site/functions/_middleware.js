// Cloudflare Pages Function, routed only for `/` (see public/_routes.json).
// `curl` and `wget` asking for the home page get the hero art as text; every
// other request goes on to the static site.
const INSTALL = 'curl -fsSL https://lazyaria.psbhatnagar.in/install.sh | sh';

export async function onRequest({ request, env, next }) {
  const url = new URL(request.url);
  const ua = request.headers.get('User-Agent') || '';
  const head = request.method === 'HEAD';
  if ((request.method !== 'GET' && !head) || url.pathname !== '/' || !/^(curl|Wget)\//.test(ua)) return next();
  const res = await env.ASSETS.fetch(new URL('/art.ansi', url));
  if (!res.ok) return next();
  let body = await res.text();
  if (!body.includes(`install: ${INSTALL}\n`)) body += `install: ${INSTALL}\n`;
  return new Response(head ? null : body, {
    headers: { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'public, max-age=300', Vary: 'User-Agent' },
  });
}
