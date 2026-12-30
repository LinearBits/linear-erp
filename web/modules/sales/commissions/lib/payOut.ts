import type { ErpRecord } from '@erp/kit/entity';
import type { EntriesResponse } from './approval';

export interface PayOut {
  readonly employeeId: string;
  readonly ids: readonly string[];
  readonly net: number;
}

const amountOf = (entry: ErpRecord) => Number(entry['commission_amount']) || 0;

export const payableEntry = (entry: ErpRecord) =>
  entry['status'] === 'approved' && !entry['payroll_item_id'];

/**
 * What one employee can be paid now: their approved entries that no payslip
 * pays, and what those come to. What comes off goes first with the largest
 * commissions, so a payout longer than one request still covers it there.
 */
export function payOutOf(entries: readonly ErpRecord[], employeeId: string): PayOut {
  const own = entries.filter((entry) => entry['employee_id'] === employeeId && payableEntry(entry));
  const off = own.filter((entry) => amountOf(entry) < 0);
  const earned = own
    .filter((entry) => amountOf(entry) >= 0)
    .sort((a, b) => amountOf(b) - amountOf(a));
  return {
    employeeId,
    ids: [...off, ...earned].map((entry) => String(entry.id)),
    net: Math.round(own.reduce((sum, entry) => sum + amountOf(entry), 0) * 1e4) / 1e4,
  };
}

/** Why the server left entries of a payout unpaid, or null when it paid them all. */
export function payOutRefusal(response: EntriesResponse, requested: number): string | null {
  const refused = response.results?.filter((result) => result.ok === false) ?? [];
  const count = Math.max(refused.length, response.failed ?? 0);
  if (count === 0) return null;
  const why = refused.find((result) => result.error)?.error ?? '';
  const what =
    count >= requested
      ? 'Nothing was paid.'
      : `${requested - count} of ${requested} entries were paid and ${count} not, so do not hand over the full amount.`;
  return why ? `${what} ${why}` : what;
}
