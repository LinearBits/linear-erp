import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { currencyMinorUnits, formatMoney } from '@erp/kit/format';

export function PaymentBalancePreview({
  rawBalance,
  paymentCurrency,
  amount,
  saving,
  onFill,
}: {
  readonly rawBalance: unknown;
  readonly paymentCurrency: string;
  readonly amount: number | null;
  readonly saving: boolean;
  readonly onFill: (value: string) => void;
}) {
  if (rawBalance === null || rawBalance === undefined || rawBalance === '') return null;
  const balance = Number(rawBalance);
  const digits = currencyMinorUnits(paymentCurrency);
  const scale = 10 ** digits;
  const balanceMinor = Math.round(balance * scale);
  if (!Number.isSafeInteger(balanceMinor) || balanceMinor < 0) return null;
  const remainder = amount === null ? null : balanceMinor - Math.round(amount * scale);
  const fillAmount = (minor: number) => onFill((minor / scale).toFixed(digits));
  return (
    <div className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 text-ink2')}>
      <span role="status">
        Open balance {formatMoney(balance, paymentCurrency)}
        {remainder !== null &&
          (remainder < 0
            ? ` · Above balance by ${formatMoney(-remainder / scale, paymentCurrency)}`
            : ` · Remaining after payment ${formatMoney(remainder / scale, paymentCurrency)}`)}
      </span>
      {balanceMinor > 0 && (
        <Btn
          type="button"
          size="sm"
          variant="quiet"
          disabled={saving}
          onClick={() => fillAmount(balanceMinor)}
        >
          Use full balance
        </Btn>
      )}
      {balanceMinor > 1 && (
        <Btn
          type="button"
          size="sm"
          variant="quiet"
          disabled={saving}
          onClick={() => fillAmount(Math.round(balanceMinor / 2))}
        >
          Use half
        </Btn>
      )}
    </div>
  );
}
