# lazyaria browser extension

Plain MV3 JavaScript modules, no bundler and no npm dependencies. `src/names.js`
is generated from `internal/browser/names.go` by `go generate .`; do not edit it.

## Build

    go run ./tools/extbuild -version 0.2.0

This writes `extension/dist/chromium/`, `extension/dist/firefox/`,
`extension/dist/lazyaria.crx` and `extension/dist/lazyaria.xpi` (unsigned).
The CRX needs the signing key: `-key FILE`, else `$LAZYARIA_CRX_KEY`, else
`~/.local/share/lazyaria-dev/crx-key.pem`. Without a key the CRX is skipped.
A key whose public half is not `browser.ChromiumKey` is refused.

## Icons and wordmark

`src/icons/*.png` come from the site's monogram (`site/src/lib/monogram.mjs`):

    node tools/exticons/icons.mjs

It needs `rsvg-convert`. The inline wordmark in `popup.html` and `options.html` is drawn from
JetBrains Mono Bold outlines (`(cd site && npm ci)` first, then `node tools/exticons/wordmark.mjs`).
Neither is part of `go generate .`; the outputs are committed. `src/fonts/` holds Hanken Grotesk
(latin, variable) from `@fontsource-variable/hanken-grotesk` 5.3.0, with its OFL licence.

## Load for development

Chromium family: open `chrome://extensions`, turn on developer mode, choose
"Load unpacked" and pick `extension/dist/chromium`. The extension ID is the one
`browser.ChromiumID()` gives. For the native host, run `laria browser install`.

Firefox: open `about:debugging`, "This Firefox", "Load Temporary Add-on", and
pick `extension/dist/firefox/manifest.json`.

## Tests

    node --test extension/test/*.test.mjs

## Known limits

- POST downloads (a form that answers with a file) are not captured. The extension sees a
  download only after the browser started it, and without `webRequest` it cannot tell a POST
  from a GET. lazyaria would fetch it with GET and get an error page or nothing, so a
  captured POST would be lost. Such downloads need the browser's own downloader.
  TODO: say this on the browser capture guide page too.
- A Firefox event page killed mid-capture leaves the download paused; it is resumed the next
  time the extension starts, so it may download in the browser if lazyaria had also taken it.
