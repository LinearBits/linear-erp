/** One suite's list-query metadata: entity (lowercase) → allowed keys. */
export interface ErpSuiteFields {
  readonly filter: Readonly<Record<string, readonly string[]>>;
  readonly sort: Readonly<Record<string, readonly string[]>>;
}

/**
 * Per-suite files generated from backend/erp/docs/openapi-metadata.json by
 * scripts/generators/build-erp-fields.mjs. A `VITE_ERP_SUITES` build narrows
 * this glob to its suites (scripts/viteErpSuites.mts), so the bundle carries
 * only the entities it can show.
 */
const suiteFiles = import.meta.glob<{ default: ErpSuiteFields }>('./fields/*.generated.ts', {
  eager: true,
});

function merge(kind: keyof ErpSuiteFields): Readonly<Record<string, readonly string[]>> {
  const out: Record<string, readonly string[]> = {};
  for (const file of Object.values(suiteFiles)) Object.assign(out, file.default[kind]);
  return out;
}

export const FILTER_FIELDS = merge('filter');
export const SORT_FIELDS = merge('sort');
