import { execSync } from 'node:child_process';
import { existsSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

// Test files run in parallel processes and several need dist/. The first to
// ask builds under a lock, the others wait and reuse that build. Under
// `node --test` the runner's pid names the run; run by hand, it always builds.
const site = join(dirname(fileURLToPath(import.meta.url)), '..');
const run = process.env.NODE_TEST_CONTEXT ? process.ppid : null;
const marker = join(tmpdir(), `lazyaria-site-built-${run}`);
const lock = join(site, '.build-lock');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

export async function ensureBuilt() {
  for (;;) {
    try { mkdirSync(lock); break; } catch (e) {
      if (e.code !== 'EEXIST') throw e;
      await sleep(200);
    }
  }
  try {
    if (run === null || !existsSync(marker) || !existsSync(join(site, 'dist/index.html'))) {
      execSync('npm run build', { cwd: site, stdio: 'inherit' });
      if (run !== null) writeFileSync(marker, '');
    }
  } finally { rmSync(lock, { recursive: true }); }
}
