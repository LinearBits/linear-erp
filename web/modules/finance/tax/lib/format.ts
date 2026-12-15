import { erpModulePath } from '@erp/erpPaths';
import { formatPercent as formatPercentTo } from '@erp/kit/format';
import type { TaxRuleRow } from './taxCoverage';

/** A rate in percent to at most three decimals ("14%", "2.125%"). */
export function formatPercent(value: number): string {
  return formatPercentTo(value, 3);
}

/** The tax screen showing one record (`rates` or `zones`). */
export function taxRecordPath(surface: 'rates' | 'zones', id: string): string {
  return `${erpModulePath('tax', surface)}?record=${encodeURIComponent(id)}`;
}

/** What sets a rate apart (compound, one tax category, inactive), or undefined for a plain one. */
export function rateNote(rate: Pick<TaxRuleRow, 'compound' | 'category' | 'active'>) {
  const notes = [
    rate.compound ? 'Compound: also taxes the tax before it' : '',
    rate.category ? `Only ${rate.category}` : '',
    rate.active ? '' : 'Inactive',
  ].filter(Boolean);
  return notes.length > 0 ? notes.join(' · ') : undefined;
}
