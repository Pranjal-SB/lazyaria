// Cloudflare Pages Function, routed only for `/` (see public/_routes.json).
// `curl` and `wget` asking for the home page get the hero art as text; every
// other request goes on to the static site.
const INSTALL = 'curl -fsSL https://lazyaria.psbhatnagar.in/install.sh | sh';

// The home page differs by User-Agent, so a shared cache must key on it.
function varyOnAgent(res) {
  if (!(res instanceof Response)) return res;
  const out = new Response(res.body, res);
  out.headers.append('Vary', 'User-Agent');
  return out;
}

export async function onRequest({ request, env, next }) {
  const url = new URL(request.url);
  const ua = request.headers.get('User-Agent') || '';
  const head = request.method === 'HEAD';
  if (url.pathname !== '/') return next();
  if ((request.method !== 'GET' && !head) || !/^(curl|Wget)\//.test(ua)) return varyOnAgent(await next());
  const res = await env.ASSETS.fetch(new URL('/art.ansi', url));
  if (!res.ok) return varyOnAgent(await next());
  let body = await res.text();
  if (!body.includes(`install: ${INSTALL}\n`)) body += `install: ${INSTALL}\n`;
  return new Response(head ? null : body, {
    headers: { 'Content-Type': 'text/plain; charset=utf-8', 'Cache-Control': 'public, max-age=300', Vary: 'User-Agent' },
  });
}
