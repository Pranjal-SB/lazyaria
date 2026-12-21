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

Maintainers publish a release by pushing a tag that looks like `vX.Y.Z`.
The release workflow needs signing keys and store tokens that only the
maintainer holds, so contributors never run it. The steps are in
[Maintaining lazyaria](docs/maintaining.md).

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
