import { fileURLToPath } from 'node:url';
import { dirname, relative, resolve } from 'node:path';
import { docUrl } from './docs-paths.mjs';

const changelogFile = resolve(fileURLToPath(new URL('../../../CHANGELOG.md', import.meta.url)));
const docsRoot = resolve(fileURLToPath(new URL('../../../docs', import.meta.url)));

// Two changes so the Markdown reads well on GitHub and on the site:
// - relative links to other .md pages become site URLs;
// - the first "# Title" is dropped, because the page template already
//   prints the title as its heading.
export function docsPlugin(ctx) {
  if (!ctx.fileURL) return null;
  const file = fileURLToPath(ctx.fileURL);
  const dir = dirname(file);
  const changelog = file === changelogFile;
  if (!changelog && relative(docsRoot, file).startsWith('..')) return null;
  let sawH1 = false;
  return {
    name: 'docs-links-and-title',
    heading(node, c) {
      if (node.depth !== 1 || sawH1) return;
      sawH1 = true;
      c.removeNode(node);
    },
    link(node, c) {
      if (changelog) return;
      const m = /^([^#?]*\.md)(#.*)?$/.exec(node.url);
      if (!m || /^[a-z][a-z0-9+.-]*:/i.test(node.url) || node.url.startsWith('/')) return;
      const target = relative(docsRoot, resolve(dir, m[1]));
      if (target.startsWith('..')) return; // outside docs/: leave the link as written
      c.setProperty(node, 'url', docUrl(target) + (m[2] ?? ''));
    },
  };
}
