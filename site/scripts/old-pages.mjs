// Builds the redirect site for the old GitHub Pages address (served under
// /lazyaria/): one HTML file per old path that sends the visitor to the same
// page on the new domain, plus install.sh and a 404.html.
// Usage: node scripts/old-pages.mjs OUT_DIR
import { mkdirSync, writeFileSync, copyFileSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';
import map from '../src/data/old-paths.json' with { type: 'json' };
import { ORIGIN as NEW } from '../src/data/site.mjs';
const root = join(dirname(fileURLToPath(import.meta.url)), '../..');
const out = process.argv[2];
if (!out) { console.error('usage: old-pages.mjs OUT_DIR'); process.exit(2); }

const esc = (s) => s.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;');

const page = (to) => `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>lazyaria has moved</title>
<meta name="robots" content="noindex">
<meta http-equiv="refresh" content="0; url=${to}">
<link rel="canonical" href="${to}">
</head>
<body>
<p>lazyaria has moved to <a href="${to}">${to}</a>.</p>
</body>
</html>
`;

function write(rel, to) {
  const f = join(out, rel);
  mkdirSync(dirname(f), { recursive: true });
  writeFileSync(f, page(esc(to)));
}

for (const [old, now] of Object.entries(map)) {
  const rel = old.replace(/^\/lazyaria/, '');
  const to = NEW + now;
  if (rel.endsWith('/')) write(rel + 'index.html', to);
  else {
    write(rel, to);
    // Also without the extension, the way the pages are served.
    write(rel.replace(/\.html$/, '') + '/index.html', to);
  }
}
write('404.html', NEW + '/');
copyFileSync(join(root, 'install.sh'), join(out, 'install.sh'));
console.log(`${Object.keys(map).length} redirects in ${out}`);
