import { formatPercent } from '@erp/kit/format';

/** `calculateCommission`: the amount, and the CommissionRule that decided it, if one did. */
export interface CommissionPreview {
  readonly commission_amount?: number;
  readonly rule_name?: string;
  readonly commission_type?: string;
  /** A percent for a percentage rule, the amount per sale for a fixed one. */
  readonly rate?: number;
  readonly tier?: string;
}

/** What decided a preview: the rule's name and what it pays, or the logic tier. */
export function previewBasis(preview: CommissionPreview, money: (value: number) => string): string {
  const rate = typeof preview.rate === 'number' ? preview.rate : undefined;
  const pays =
    rate === undefined
      ? ''
      : preview.commission_type === 'fixed_amount'
        ? `${money(rate)} per sale`
        : `${formatPercent(rate, 2)} rate`;
  return (
    [preview.rule_name, pays, preview.tier ? `Tier ${preview.tier}` : '']
      .filter(Boolean)
      .join(' · ') || 'Active commission rules applied'
  );
}
