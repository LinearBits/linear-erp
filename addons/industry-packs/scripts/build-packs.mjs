import { readFileSync, writeFileSync } from 'node:fs';
import { catalog } from '../dist/index.js';

const pkg = JSON.parse(readFileSync(new URL('../package.json', import.meta.url), 'utf8'));
if (catalog.version !== pkg.version) {
  throw new Error(`src/index.ts version ${catalog.version} does not match package.json ${pkg.version}`);
}
writeFileSync(new URL('../dist/packs.json', import.meta.url), `${JSON.stringify(catalog, null, 2)}\n`);
