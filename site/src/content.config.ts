import { defineCollection } from 'astro:content';
import { glob } from 'astro/loaders';
import { docsSchema } from '@astrojs/starlight/schema';
import { docId } from './lib/docs-paths.mjs';

// The Markdown stays in ../docs, where GitHub renders it. The just-the-docs
// keys (parent, nav_order, has_children, permalink) are ignored here; the
// sidebar order lives in astro.config.mjs.
export const collections = {
  docs: defineCollection({
    loader: glob({
      base: '../docs',
      pattern: '**/*.md',
      generateId: ({ entry }) => docId(entry),
    }),
    schema: docsSchema(),
  }),
  // The repository's CHANGELOG.md, shown at /changelog/ (src/pages/changelog.astro).
  changelog: defineCollection({
    loader: glob({ base: '..', pattern: 'CHANGELOG.md' }),
  }),
  // Body text of each homepage feature (no front matter); the list and the titles are in src/data/features.json.
  features: defineCollection({
    loader: glob({ base: './src/content/features', pattern: '*.md' }),
  }),
};
