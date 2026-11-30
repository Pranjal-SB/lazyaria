// The one place the public address and the install command are written.
// internal/demo/sim.go keeps a Go copy of ORIGIN; test/build.test.mjs checks they match.
export const ORIGIN = 'https://lazyaria.psbhatnagar.in';
export const INSTALL = `curl -fsSL ${ORIGIN}/install.sh | sh`;
