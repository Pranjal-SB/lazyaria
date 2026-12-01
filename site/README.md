# lazyaria site

Astro and Starlight. The docs are the Markdown in `../docs`; this folder only
themes and builds them. Docs are served under `/docs/`, and
`src/data/old-paths.json` maps the old just-the-docs URLs to the new ones
(regenerate with `node scripts/old-paths.mjs`).

```sh
nvm use          # Node from .nvmrc
npm ci
sh scripts/build-wasm.sh   # the live terminal: needs Go, brotli, network; dev works without it
npm run dev      # local preview
npm run build    # writes dist/ (needs public/tui from build-wasm.sh)
CHROMIUM=/usr/bin/chromium npm test   # builds the wasm (needs Go, brotli, network for the forks), builds the site, then checks dist/ (the page tests need a Chromium)
```

`public/install.sh` is a copy of the root `install.sh`, written by
`go generate .`. Do not edit it. JetBrains Mono (OFL) is self-hosted from `public/fonts`. Azeret Mono and
Hanken Grotesk (both OFL) come from fontsource packages and are bundled into
the build.

The icons come from `node scripts/monogram.mjs` (glyph outlines) and `CHROMIUM=/usr/bin/chromium node scripts/icons.mjs` (the files in `public/`).
