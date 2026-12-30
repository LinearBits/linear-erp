import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { isoDayOf } from '@erp/kit/days';
import { formatPercent } from '@erp/kit/format';
import { PROMOTION_STATUSES } from './statuses';

/** Promotions hub figures: what is live, what ends soon, and what is used most. */

const num = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

const day = (value: unknown): string => isoDayOf(value) ?? '';

export function usesRemaining(row: ErpRecord): number | null {
  const cap = num(row['max_uses']);
  return cap > 0 ? Math.max(0, cap - num(row['current_uses'])) : null;
}

export function usageStatus(row: ErpRecord): 'uncapped' | 'available' | 'low' | 'exhausted' {
  const remaining = usesRemaining(row);
  if (remaining === null) return 'uncapped';
  if (remaining === 0) return 'exhausted';
  return remaining <= num(row['max_uses']) * 0.2 ? 'low' : 'available';
}

/** Active promotions whose window closes between `today` and `horizon`, soonest first. */
export function endingSoon(
  rows: readonly ErpRecord[],
  today: string,
  horizon: string,
): readonly ErpRecord[] {
  return rows
    .filter((row) => {
      const ends = day(row['ends_at']);
      return (
        String(row['status'] ?? '').toLowerCase() === 'active' &&
        day(row['starts_at']) <= today &&
        usesRemaining(row) !== 0 &&
        ends >= today &&
        ends <= horizon
      );
    })
    .sort((a, b) => day(a['ends_at']).localeCompare(day(b['ends_at'])));
}

/** Offers with a start date still ahead, including those launched in advance. */
export function scheduled(rows: readonly ErpRecord[], today: string): readonly ErpRecord[] {
  return rows
    .filter(
      (row) =>
        ['draft', 'active'].includes(String(row['status'] ?? '').toLowerCase()) &&
        usesRemaining(row) !== 0 &&
        day(row['starts_at']) > today,
    )
    .sort((a, b) => day(a['starts_at']).localeCompare(day(b['starts_at'])));
}

/** Most used first; a promotion with a cap reports how full it is (0–1). */
export function mostUsed(
  rows: readonly ErpRecord[],
  limit = 6,
): readonly { readonly row: ErpRecord; readonly uses: number; readonly fill: number | null }[] {
  return rows
    .map((row) => {
      const uses = num(row['current_uses']);
      const cap = num(row['max_uses']);
      return { row, uses, fill: cap > 0 ? Math.min(1, uses / cap) : null };
    })
    .filter((entry) => entry.uses > 0)
    .sort((a, b) => b.uses - a.uses)
    .slice(0, limit);
}

/** How many promotions there are of each type. */
export function typeCounts(rows: readonly ErpRecord[]): Readonly<Record<string, number>> {
  const out: Record<string, number> = {};
  for (const row of rows) {
    const type = String(row['promotion_type'] ?? 'other');
    out[type] = (out[type] ?? 0) + 1;
  }
  return out;
}

/** A promotion's status as its option; an unknown one shows as itself. */
export function promotionStatusOption(value: unknown): ErpFieldOption {
  const status = String(value ?? '').toLowerCase();
  return (
    PROMOTION_STATUSES.find((option) => option.value === status) ?? {
      value: status,
      label: status || '—',
      tone: 'neutral',
    }
  );
}

/** The rule in a few words for a list row ("15% off", "Buy X, get Y"). */
export function ruleSummary(row: ErpRecord, money: (value: number) => string): string {
  const value = num(row['discount_value']);
  switch (String(row['promotion_type'] ?? '')) {
    case 'percentage':
      return `${formatPercent(value, 2)} off`;
    case 'fixed_amount':
      return `${money(value)} off`;
    case 'buy_x_get_y':
      return num(row['buy_quantity']) > 0 && num(row['get_quantity']) > 0
        ? `Buy ${num(row['buy_quantity'])}, get ${num(row['get_quantity'])} free`
        : 'Buy X, get Y';
    case 'tiered_discount':
      return 'Spend tiers';
    default:
      return '';
  }
}
