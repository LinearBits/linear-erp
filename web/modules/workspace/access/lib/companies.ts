import type { ErpRecord } from '@erp/kit/entity';

export type CompanyStatusFilter = 'all' | 'active' | 'inactive';

const SEARCHED = ['name', 'legal_name', 'code', 'city', 'country', 'tax_id'] as const;

/** A trimmed string field of a company record, or `''`. */
export function companyField(record: ErpRecord, key: string): string {
  const value = record[key];
  return typeof value === 'string' ? value.trim() : '';
}

export function companyId(record: ErpRecord): string {
  return typeof record.id === 'string' ? record.id : '';
}

export function isActiveCompany(record: ErpRecord): boolean {
  return record['is_active'] !== false;
}

/** "Lisbon, Portugal". */
export function companyPlace(record: ErpRecord): string {
  return [companyField(record, 'city'), companyField(record, 'country')].filter(Boolean).join(', ');
}

/** Companies in `status` whose name, legal name, code, place or tax ID holds `search`. */
export function filterCompanies(
  companies: readonly ErpRecord[],
  search: string,
  status: CompanyStatusFilter,
): ErpRecord[] {
  const needle = search.trim().toLowerCase();
  return companies.filter((c) => {
    if (status === 'active' && !isActiveCompany(c)) return false;
    if (status === 'inactive' && isActiveCompany(c)) return false;
    if (!needle) return true;
    return SEARCHED.some((k) => companyField(c, k).toLowerCase().includes(needle));
  });
}

/** The distinct non-empty values of one field, in first-seen order. */
export function distinctField(companies: readonly ErpRecord[], key: string): string[] {
  return [...new Set(companies.map((c) => companyField(c, key)).filter(Boolean))];
}
