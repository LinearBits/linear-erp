import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

function readCssWithImports(filePath: string): string {
  const raw = readFileSync(filePath, 'utf8');
  return raw.replace(/@import\s+['"](\.[^'"]+)['"]\s*;/g, (_, rel: string) =>
    readCssWithImports(resolve(dirname(filePath), rel)),
  );
}

/**
 * A studio stylesheet as written before it was scoped for the ERP: without
 * the `.erp-price-tags` prefix and `--pt-` token names, and with the double
 * quotes the standalone app's formatter wrote, so assertions about its rules
 * read as they did there.
 */
export function readStudioCss(path: string): string {
  const filePath = path.startsWith('src/modules/sales/price-tags/')
    ? fileURLToPath(
        new URL(`../${path.slice('src/modules/sales/price-tags/'.length)}`, import.meta.url),
      )
    : path;
  return readCssWithImports(filePath)
    .replace(/\.erp-price-tags /g, '')
    .replace(/--pt-/g, '--')
    .replace(/'/g, '"');
}
