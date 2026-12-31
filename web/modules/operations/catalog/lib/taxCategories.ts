import { createRuntimeToken } from '@/lib/runtime/appRuntimeTypes';
import { currentAppRuntime } from '@/lib/runtime/currentAppRuntime';
import type { ErpFieldOption } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import { currentAccountScope, currentSelection } from '@erp-platform/api/session';

/** A product in this category is sold without tax, whatever its rate. */
const EXEMPT: ErpFieldOption = { value: 'exempt', label: 'Exempt (no tax)' };
const MAX_CATEGORIES = 100;
const FRESH_MS = 60_000;

/** Taxes match a category whatever its capitals. */
const nameKey = (category: string) => category.trim().toLowerCase();

export const isTaxExempt = (category: string) => nameKey(category) === EXEMPT.value;

/** The values a column holds; none for a role that may not read it. */
async function valuesOf(entity: string, column: string, signal?: AbortSignal): Promise<string[]> {
  try {
    const page = await listEntities(entity, { size: MAX_CATEGORIES, groupBy: column, signal });
    return Object.keys(page.groupCounts ?? {}).filter((value) => value !== 'Ungrouped');
  } catch (err) {
    if (err instanceof ErpApiError && err.status === 403) return [];
    throw err;
  }
}

/** What a tax category can be: exempt, and those the company's tax rates and products use. */
export async function readTaxCategories(signal?: AbortSignal): Promise<readonly ErpFieldOption[]> {
  const [rates, products] = await Promise.all([
    valuesOf('TaxRule', 'product_category', signal),
    valuesOf('Product', 'tax_category', signal),
  ]);
  const names = new Map<string, string>();
  for (const value of [...rates, ...products]) {
    const key = nameKey(value);
    if (key && !isTaxExempt(key) && !names.has(key)) names.set(key, value.trim());
  }
  return [
    EXEMPT,
    ...[...names.values()]
      .sort((a, b) => a.localeCompare(b))
      .map((name) => ({ value: name, label: name })),
  ];
}

interface Known {
  workspace: string;
  at: number;
  options: readonly ErpFieldOption[];
}

const KNOWN = createRuntimeToken<Known>('erp:tax-categories');

/**
 * The same for the product form, whose fields are declared once for every
 * workspace: what is known now, read again in the background. The form asks at
 * every change of it.
 */
export function taxCategorySuggestions(): readonly ErpFieldOption[] {
  const open = currentSelection();
  const workspace = open ? `${currentAccountScope()}/${open.tenantId}/${open.companyId ?? ''}` : '';
  const known = currentAppRuntime().get(KNOWN, () => ({ workspace: '', at: 0, options: [EXEMPT] }));
  if (known.workspace !== workspace) Object.assign(known, { workspace, at: 0, options: [EXEMPT] });
  if (workspace && Date.now() - known.at > FRESH_MS) {
    known.at = Date.now();
    void readTaxCategories()
      .then((options) => {
        if (known.workspace === workspace) known.options = options;
      })
      .catch((err) => {
        console.warn('Could not refresh tax category suggestions:', err);
      });
  }
  return known.options;
}
