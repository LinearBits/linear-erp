import { chromeText, cn } from '@linearbits/sdk/ui';

export interface ChargeBreakdownTax {
  readonly amount: number;
  readonly percentage: number;
  readonly label?: string | undefined;
}

export interface ChargeBreakdownProps {
  readonly subtotal: number;
  readonly subtotalLabel?: string | undefined;
  readonly discount?: number | undefined;
  readonly discountLabel?: string | undefined;
  readonly total: number;
  readonly totalLabel?: string | undefined;
  readonly currency?: string | undefined;
  readonly tax?: ChargeBreakdownTax | undefined;
  readonly taxStatus?: 'calculated' | 'failed' | 'not_applicable' | undefined;
  readonly isFetching?: boolean | undefined;
  readonly formatAmount?: ((amount: number, currency: string) => string) | undefined;
  readonly className?: string | undefined;
}

function defaultFormatAmount(amount: number, currency: string): string {
  try {
    return new Intl.NumberFormat(undefined, {
      style: 'currency',
      currency,
    }).format(amount);
  } catch {
    return `${currency} ${amount.toFixed(2)}`;
  }
}

/**
 * ChargeBreakdown — itemized subtotal, discount, tax estimate (with graceful
 * fallback when tax lookup fails), and total summary ledger for invoices, POS
 * checkouts, purchase orders, and subscription billing.
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/interfaces/Billing/ChargeBreakdown.tsx` (Apache-2.0).
 */
export function ChargeBreakdown({
  subtotal,
  subtotalLabel = 'Subtotal',
  discount = 0,
  discountLabel = 'Discount',
  total,
  totalLabel = 'Total due today',
  currency = 'USD',
  tax,
  taxStatus = 'not_applicable',
  isFetching = false,
  formatAmount = defaultFormatAmount,
  className,
}: ChargeBreakdownProps) {
  const showSubtotal =
    total !== subtotal || discount > 0 || (taxStatus === 'calculated' && (tax?.amount ?? 0) > 0);

  return (
    <div
      aria-busy={isFetching || undefined}
      className={cn(
        'text-ink2 transition-opacity duration-150',
        isFetching && 'opacity-50',
        className,
      )}
    >
      {showSubtotal && (
        <div
          className={cn(
            chromeText.sm,
            'flex items-center justify-between gap-2 border-b border-border-default py-2',
          )}
        >
          <span>{subtotalLabel}</span>
          <span className="text-end font-mono tabular-nums" translate="no">
            {formatAmount(subtotal, currency)}
          </span>
        </div>
      )}

      {discount > 0 && (
        <div
          className={cn(
            chromeText.sm,
            'flex items-center justify-between gap-2 border-b border-border-default py-2 text-good',
          )}
        >
          <span>{discountLabel}</span>
          <span className="text-end font-mono tabular-nums" translate="no">
            -{formatAmount(discount, currency)}
          </span>
        </div>
      )}

      {taxStatus === 'calculated' && tax && tax.amount > 0 && (
        <div
          className={cn(
            chromeText.sm,
            'flex items-center justify-between gap-2 border-b border-border-default py-2',
          )}
        >
          <span>
            {tax.label ?? 'Tax'} ({tax.percentage}%)
          </span>
          <span className="text-end font-mono tabular-nums" translate="no">
            {formatAmount(tax.amount, currency)}
          </span>
        </div>
      )}

      {taxStatus === 'failed' && (
        <div className={cn(chromeText.xs, 'border-b border-border-default py-2 text-ink3')}>
          Tax could not be estimated and may be applied separately.
        </div>
      )}

      <div className="flex items-center justify-between gap-2 py-2.5 text-base font-medium text-ink">
        <span>{totalLabel}</span>
        <span className="text-end font-mono tabular-nums" translate="no">
          {formatAmount(total, currency)}
        </span>
      </div>
    </div>
  );
}
