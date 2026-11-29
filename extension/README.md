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

## Load for development

Chromium family: open `chrome://extensions`, turn on developer mode, choose
"Load unpacked" and pick `extension/dist/chromium`. The extension ID is the one
`browser.ChromiumID()` gives. For the native host, run `laria browser install`.

Firefox: open `about:debugging`, "This Firefox", "Load Temporary Add-on", and
pick `extension/dist/firefox/manifest.json`.

## Tests

    node --test extension/test/
