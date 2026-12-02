// Writes src/data/old-paths.json: the old just-the-docs URL of every page
// in docs/ (served under /lazyaria/) and its address on this site.
// Run from site/: node scripts/old-paths.mjs
import { readdirSync, writeFileSync, mkdirSync } from 'node:fs';
import { join } from 'node:path';
import { docUrl } from '../src/lib/docs-paths.mjs';

const docs = new URL('../../docs/', import.meta.url).pathname;
const pages = readdirSync(docs, { recursive: true }).filter((f) => f.endsWith('.md')).sort();
// A section's own page is a one-line index; its old address leads to the
// section's first page in the sidebar.
const first = { concepts: 'the-daemon', 'getting-started': 'installation', guides: 'terminal-interface', reference: 'commands' };
const map = {};
for (const f of pages) {
  const p = f.replace(/\.md$/, '');
  const dir = p.replace(/(^|\/)(index|README)$/, '');
  // just-the-docs: section indexes are /<dir>/, other pages /<path>.html,
  // the README (permalink /) is the site root.
  const old = /(^|\/)(index|README)$/.test(p) ? `/lazyaria/${dir}${dir ? '/' : ''}` : `/lazyaria/${p}.html`;
  map[old] = f === 'README.md' ? '/' : first[dir] && /(^|\/)index$/.test(p) ? docUrl(`${dir}/${first[dir]}.md`) : docUrl(f);
}
const out = new URL('../src/data/old-paths.json', import.meta.url).pathname;
mkdirSync(join(out, '..'), { recursive: true });
writeFileSync(out, JSON.stringify(map, null, 2) + '\n');
console.log(`${pages.length} paths`);
