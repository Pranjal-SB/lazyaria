# Contributing

Bug reports and ideas are welcome as issues. Please open an issue before a
large change, so we can agree on the approach first.

## Build and test

You need Go 1.27 or newer, and aria2 for the end-to-end tests.

```sh
go build -o lazyaria .
go vet ./...
go test -race ./...
go test -race -timeout 20m -tags e2e -v ./e2e/    # needs aria2c
e2e/install-test.sh    # install.sh in containers; needs docker and python3
```

The command, key and settings reference pages are generated from the
code. After you change a command's help, a flag, a key or a setting, run
`go generate .`. A test fails when the pages are out of date.

`docs/install.sh` is a copy of `install.sh`, so the docs site serves it.
After you change `install.sh`, run `go generate .` to copy it.

## Pull requests

- Use [Conventional Commits](https://www.conventionalcommits.org/) for
  commit messages, for example `fix(cli): say when a setting takes effect`.
  The release notes are built from them.
- Keep files small and focused. Split a file before it grows large.
- Add or update tests for the change, and update the docs when behavior
  changes.

## Releasing

Pushing a tag that starts with `v` runs the release workflow. CI does not
run on tag pushes; the release waits for the CI run on the tagged commit
(from its branch push) and fails if that run did not succeed. To start a
release by hand for an existing tag:

```sh
gh workflow run release.yml -f tag=v0.1.0
```

A release always publishes the tarballs and `checksums.txt` to GitHub.
It also publishes `lazyaria.crx`, the Chromium extension, which is in
every tarball and in `checksums.txt` too. `laria browser install` falls
back to downloading it from the release.
The Homebrew cask and the AUR package are configured in `.goreleaser.yaml`
but stay off until their secret exists. Without the secret the release
skips that upload and still succeeds.

The release fails when the Actions secret `CRX_PRIVATE_KEY` is empty,
because a release without the extension would break `laria browser
install`. It holds the PEM text of the extension's signing key. The key
fixes the extension's ID for good, so keep a copy in a password manager.
The release builds the extension with `tools/extbuild`, which refuses a
key that does not match `ChromiumKey` in `internal/browser/names.go`.
To make a key and set it:

```sh
openssl genrsa -out crx.pem 2048
openssl rsa -in crx.pem -pubout -outform DER | base64 -w0   # the new ChromiumKey
gh secret set CRX_PRIVATE_KEY < crx.pem
```

Put the printed public key into `ChromiumKey`, run `go generate .`, and
commit both before you tag. On macOS, use `base64 | tr -d '\n'` in place
of `base64 -w0`. A local build with the dev key (the default for
`go run ./tools/extbuild`) has a different extension ID from a release.
A local CRX needs a signing key that matches `ChromiumKey`; without one,
extbuild skips the CRX. A release tag must look like `vX.Y.Z`: extbuild
rejects a suffix such as `-rc.1`.

Each release also submits the Firefox add-on, the same for Zen, to
addons.mozilla.org (AMO) as a new version of the listed add-on, when the
Actions secrets `AMO_JWT_ISSUER` and `AMO_JWT_SECRET` are set. Create them
at <https://addons.mozilla.org/developers/addon/api/key/>:

```sh
gh secret set AMO_JWT_ISSUER
gh secret set AMO_JWT_SECRET
```

The submission is its own job, `amo`, which runs after the release job
succeeded. The first time, when AMO does not know the add-on yet, it also
sends the listing from `extension/amo-metadata.json`, which creates the
listed add-on; later releases send only the new version, so edits made
on AMO stay. Without the secrets the job prints a notice and still
succeeds. AMO reviews each listed version, so it appears on the add-on
page only after review; the workflow does not wait for that. A version
number can be uploaded to AMO only once: to submit a tag again, bump the
version. The tag's version is what extbuild writes into the manifest.

To switch on Homebrew:

1. Create the public repository `Pranjal-SB/homebrew-tap`, with a first
   commit so it has a default branch.
2. Create a fine-grained personal access token limited to that repository,
   with "Contents: read and write".
3. Add it to this repository as the Actions secret
   `HOMEBREW_TAP_GITHUB_TOKEN`.

The next release writes `Casks/lazyaria.rb` there. Users install it with
`brew install Pranjal-SB/tap/lazyaria`, which also installs aria2.

To switch on the AUR:

1. Create an account on aur.archlinux.org and add an SSH public key to it.
   Use a key made only for this, without a passphrase.
2. Add the private key to this repository as the Actions secret
   `AUR_SSH_PRIVATE_KEY`.

The next release pushes `PKGBUILD` and `.SRCINFO` to
`ssh://aur@aur.archlinux.org/lazyaria-bin.git`; the first push creates
the package. Users install it with an AUR helper, for example
`yay -S lazyaria-bin`, which also installs aria2. To
put a maintainer line in the PKGBUILD, add `maintainers` under `aurs` in
`.goreleaser.yaml`.

Both skip pre-release tags such as `v0.2.0-rc.1`. To check the config
and see the generated files in `dist/` without publishing anything:

```sh
go run github.com/goreleaser/goreleaser/v2@latest check
go run github.com/goreleaser/goreleaser/v2@latest release --snapshot --clean
```

## The documentation site

The pages in `docs/` are built into the website in `site/` (Astro and
Starlight) and served at https://lazyaria.psbhatnagar.in/docs/. Pushing a
`v*` tag runs `.github/workflows/site.yml`, which waits for CI on that
commit, then builds and deploys the site.
A new page also needs an entry in the sidebar in `site/astro.config.mjs`
and a run of `node site/scripts/old-paths.mjs`. See `site/README.md` to
build the site locally. The install script is served at
https://lazyaria.psbhatnagar.in/install.sh from a copy that
`go generate .` writes.
