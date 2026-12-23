import { formatPercent } from '@erp/kit/format';

/** `calculateCommission`: the amount, and the CommissionRule that decided it, if one did. */
export interface CommissionPreview {
  readonly commission_amount?: number;
  readonly rule_name?: string;
  readonly commission_type?: string;
  /** A percent for a percentage rule, the amount per sale or invoice for a fixed one. */
  readonly rate?: number;
  readonly tier?: string;
  /** For an invoice: when the rule pays for it. */
  readonly earn_on?: string;
}

export type SimulatedChannel = 'pos' | 'invoice';

/** What decided a preview: the rule's name and what it pays, or the logic tier. */
export function previewBasis(
  preview: CommissionPreview,
  money: (value: number) => string,
  channel: SimulatedChannel = 'pos',
): string {
  if (channel === 'invoice' && !preview.earn_on) {
    return 'No active rule counts invoices for this person';
  }
  const rate = typeof preview.rate === 'number' ? preview.rate : undefined;
  const pays =
    rate === undefined
      ? ''
      : preview.commission_type === 'fixed_amount'
        ? `${money(rate)} per ${channel === 'invoice' ? 'invoice' : 'sale'}`
        : `${formatPercent(rate, 2)} rate`;
  return (
    [
      preview.rule_name,
      pays,
      preview.tier ? `Tier ${preview.tier}` : '',
      preview.earn_on === 'paid' ? 'earned when it is paid in full' : '',
      preview.earn_on === 'issued' ? 'earned when it is issued' : '',
    ]
      .filter(Boolean)
      .join(' · ') || 'Active commission rules applied'
  );
}
