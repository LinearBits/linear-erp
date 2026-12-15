import type { EntityRecord } from '@linearbits/sdk';
import type { EntityRows } from '@erp/kit/rows';

/**
 * A tiered discount's spend tiers in the promotion form, stored the way the
 * promotions service accepts them (`normalizeTiers`): `[{min_amount,
 * percentage}]`, a minimum spend of 0 or more, a percentage above 0 and at
 * most 100, and no two tiers at the same spend.
 */
export const SPEND_TIER_ROWS: EntityRows = {
  noun: 'tier',
  empty: 'No spend tiers yet. A tiered discount needs at least one.',
  fields: [
    { key: 'min_amount', label: 'Spend from', type: 'money', required: true, placeholder: '100' },
    { key: 'percentage', label: 'Percent off', type: 'percent', required: true, placeholder: '5' },
  ],
  toItem: (row: EntityRecord) => ({ min_amount: row['min_amount'], percentage: row['percentage'] }),
  check: (row, index, rows) => {
    const min = Number(row['min_amount']);
    const pct = Number(row['percentage']);
    if (min < 0) return 'Spend from must be 0 or more.';
    if (pct <= 0 || pct > 100) return 'Percent off must be above 0 and at most 100.';
    if (rows.some((other, at) => at !== index && Number(other['min_amount']) === min))
      return 'Another tier starts at this spend. Change one of them.';
    return null;
  },
};
