import { readFileSync } from 'node:fs';

/**
 * A studio stylesheet as written before it was scoped for the ERP: without
 * the `.erp-price-tags` prefix and `--pt-` token names, and with the double
 * quotes the standalone app's formatter wrote, so assertions about its rules
 * read as they did there.
 */
export function readStudioCss(path: string): string {
  const source = path.startsWith('src/modules/sales/price-tags/')
    ? new URL(`../${path.slice('src/modules/sales/price-tags/'.length)}`, import.meta.url)
    : path;
  return readFileSync(source, 'utf8')
    .replace(/\.erp-price-tags /g, '')
    .replace(/--pt-/g, '--')
    .replace(/'/g, '"');
}
