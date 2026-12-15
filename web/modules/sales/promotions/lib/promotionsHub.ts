import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { formatPercent } from '@erp/kit/format';
import { PROMOTION_STATUSES } from '../statuses';

/** Promotions hub figures: what is live, what ends soon, and what is used most. */

const num = (value: unknown): number => {
  const n = Number(value);
  return Number.isFinite(n) ? n : 0;
};

const day = (value: unknown): string =>
  typeof value === 'string' && /^\d{4}-\d{2}-\d{2}/.test(value) ? value.slice(0, 10) : '';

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
        String(row['status'] ?? '').toLowerCase() === 'active' && ends >= today && ends <= horizon
      );
    })
    .sort((a, b) => day(a['ends_at']).localeCompare(day(b['ends_at'])));
}

/** Drafts with a start date still ahead. */
export function scheduled(rows: readonly ErpRecord[], today: string): readonly ErpRecord[] {
  return rows
    .filter(
      (row) =>
        String(row['status'] ?? '').toLowerCase() === 'draft' && day(row['starts_at']) > today,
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
      return 'Buy X, get Y';
    case 'tiered_discount':
      return 'Spend tiers';
    default:
      return '';
  }
}
