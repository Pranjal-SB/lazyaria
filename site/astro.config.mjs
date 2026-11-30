import { defineConfig } from 'astro/config';
import starlight from '@astrojs/starlight';
import { satteri } from '@astrojs/markdown-satteri';
import { docsPlugin } from './src/lib/remark-docs.mjs';

export default defineConfig({
  site: 'https://lazyaria.psbhatnagar.in',
  trailingSlash: 'always',
  markdown: { processor: satteri({ mdastPlugins: [docsPlugin] }) },
  integrations: [
    starlight({
      title: 'lazyaria',
      description: 'A download manager for the terminal, powered by aria2.',
      social: [{ icon: 'github', label: 'GitHub', href: 'https://github.com/Pranjal-SB/lazyaria' }],
      // Dark by default: seed the choice Starlight reads before it paints. The
      // switcher still offers light and auto.
      head: [
        {
          tag: 'script',
          content:
            "try{if(localStorage.getItem('starlight-theme')===null)localStorage.setItem('starlight-theme','dark')}catch(e){}",
        },
      ],
      customCss: [
        '@fontsource-variable/bricolage-grotesque',
        '@fontsource-variable/jetbrains-mono',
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
          ],
        },
        {
          label: 'Concepts',
          items: ['docs/concepts/the-daemon', 'docs/concepts/files', 'docs/concepts/the-engine'],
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
      ],
    }),
  ],
});
