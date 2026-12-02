import { existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

// The tests check a finished build; `npm test` builds first.
export function requireDist() {
  if (!existsSync(join(dirname(fileURLToPath(import.meta.url)), '../dist/index.html'))) {
    throw new Error('dist/ is missing; run npm test');
  }
}
