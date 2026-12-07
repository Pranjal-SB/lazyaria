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

- The form check is on the URL that served the file (`finalUrl`, else `url`). A POST that got a
  301, 302 or 303 is captured, because the browser fetched the final URL with GET. A 307 or 308
  keeps the POST, so that download stays in the browser; it is logged under the final URL.
  `webRequest` (observe only) records POSTs for 60 s, in memory. If the worker is killed
  between the submit and the download, the download is captured and fails; this is rare.
- A Firefox event page killed mid-capture leaves the download paused; it is resumed the next
  time the extension starts, so it may download in the browser if lazyaria had also taken it.

## Popup rows and badge

- A download the browser keeps gets a popup row with one reason: `old`, `post`, `error`,
  `no-access`, `refused` or `unseen`. Your own choices leave no row: capture off, a private
  window, the never list, lazyaria's own downloads, non-HTTP schemes, and an in-flight repeat.
  On Chromium, `unseen` is an `onCreated` with no `onDeterminingFilename`.
- The toolbar badge lives in `storage.session`: a green count of new captures, and an orange
  `!` for a download left by mistake (`post`, `error`, `refused`, `unseen`, `no-access`).
  Opening the popup clears both.
