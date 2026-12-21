import { defineConfig } from 'astro/config';
import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { ORIGIN } from './src/data/site.mjs';
import starlight from '@astrojs/starlight';
import { satteri } from '@astrojs/markdown-satteri';
import { docsPlugin } from './src/lib/remark-docs.mjs';

// The wasm and its loader are cached for a year, so their URLs carry a hash
// of their content. `astro dev` runs without them (the pane stays on its
// recorded frames); a build needs them.
const dev = process.argv.includes('dev');
let warned = false;
const hash = (f) => {
  try {
    return createHash('sha256').update(readFileSync(new URL('./public/tui/' + f, import.meta.url))).digest('hex').slice(0, 10);
  } catch (e) {
    if (e.code !== 'ENOENT') throw e;
    if (!dev) throw new Error(`public/tui/${f} is missing; run sh scripts/build-wasm.sh first`);
    if (!warned) console.warn('public/tui is missing; the live pane needs sh scripts/build-wasm.sh');
    warned = true;
    return 'dev';
  }
};

export default defineConfig({
  vite: { define: { __WASM_V__: JSON.stringify(hash('lazyaria.wasm')), __EXEC_V__: JSON.stringify(hash('wasm_exec.js')) } },
  site: ORIGIN,
  trailingSlash: 'always',
  markdown: { processor: satteri({ mdastPlugins: [docsPlugin] }) },
  integrations: [
    starlight({
      title: 'lazyaria',
      description: 'A download manager for the terminal, built on aria2.',
      social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/Pranjal-SB/lazyaria' }],
      favicon: '/favicon.svg',
      disable404Route: true,
      // Dark by default: seed the choice Starlight reads before it paints. The
      // switcher still offers light and auto.
      head: [
        { tag: 'link', attrs: { rel: 'icon', href: '/favicon-32.png', sizes: '32x32', type: 'image/png' } },
        { tag: 'link', attrs: { rel: 'icon', href: '/favicon-16.png', sizes: '16x16', type: 'image/png' } },
        { tag: 'link', attrs: { rel: 'apple-touch-icon', href: '/apple-touch-icon.png' } },
        { tag: 'meta', attrs: { property: 'og:image', content: ORIGIN + '/og.png' } },
        { tag: 'meta', attrs: { name: 'twitter:image', content: ORIGIN + '/og.png' } },
        {
          tag: 'script',
          content:
            "try{if(localStorage.getItem('starlight-theme')===null)localStorage.setItem('starlight-theme','dark')}catch(e){}",
        },
      ],
      customCss: [
        '@fontsource-variable/azeret-mono',
        '@fontsource-variable/hanken-grotesk',
        './src/styles/tokens.css',
        './src/styles/starlight.css',
      ],
      sidebar: [
        { label: 'Overview', slug: 'docs' },
        {
          label: 'Getting started',
          items: ['docs/getting-started/installation', 'docs/getting-started/first-download'],
        },
        {
          label: 'Guides',
          items: [
            'docs/guides/terminal-interface',
            'docs/guides/refresh-an-expired-link',
            'docs/guides/use-from-scripts',
            'docs/guides/updates',
            'docs/guides/speed-limits',
            'docs/guides/torrents',
            'docs/guides/browser-capture',
            'docs/guides/videos',
            'docs/guides/settings',
            'docs/guides/desktop',
          ],
        },
        {
          label: 'Concepts',
          items: [
            'docs/concepts/the-daemon',
            'docs/concepts/the-queue',
            'docs/concepts/files',
            'docs/concepts/the-engine',
          ],
        },
        {
          label: 'Reference',
          items: [
            'docs/reference/commands',
            'docs/reference/exit-codes',
            'docs/reference/files-and-paths',
            'docs/reference/keys',
            'docs/reference/settings',
            'docs/reference/troubleshooting',
          ],
        },
        'docs/comparison',
        { label: 'Changelog', link: '/changelog/' },
      ],
    }),
  ],
});
