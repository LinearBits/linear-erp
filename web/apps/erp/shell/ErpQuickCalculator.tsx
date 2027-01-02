import { useRef, useState } from 'react';
import { CalculatorIcon, RotateCcwIcon } from 'lucide-react';
import { Button, chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { CopyButton } from '@erp/components/CopyButton';
import { formatDecimal } from '@erp/kit/format';
import { amountMinor } from '@erp/kit/refundCredit';

const EMPTY = { amount: '', discount: '', tax: '' };
const RATE_DIGITS = 4;
const RATE_MAX = 100 * 10 ** RATE_DIGITS;

function parseEntry(text: string, decimals: number, max: number) {
  const value = text.trim().replace(',', '.');
  if (!value) return 0;
  if (!/^(?:\d+(?:\.\d*)?|\.\d+)$/.test(value)) return null;
  const units = amountMinor(value.replace(/^\./, '0.').replace(/\.$/, ''), decimals);
  return units !== null && units <= max ? units : null;
}

function percentage(cents: number, rate: number) {
  // Round each line to cents before applying the next rate.
  const divisor = BigInt(RATE_MAX);
  return Number((BigInt(cents) * BigInt(rate) + divisor / 2n) / divisor);
}

function calculate(values: typeof EMPTY) {
  const amount = parseEntry(values.amount, 2, 999_999_999_999);
  const discountRate = parseEntry(values.discount, RATE_DIGITS, RATE_MAX);
  const taxRate = parseEntry(values.tax, RATE_DIGITS, RATE_MAX);
  if (amount === null || discountRate === null || taxRate === null) {
    const rateError = `Use 0–100 with up to ${RATE_DIGITS} decimals.`;
    return {
      errors: {
        amount:
          amount === null
            ? 'Use a nonnegative amount with up to 10 digits and 2 decimals.'
            : undefined,
        discount: discountRate === null ? rateError : undefined,
        tax: taxRate === null ? rateError : undefined,
      },
    };
  }
  const discount = percentage(amount, discountRate);
  const tax = percentage(amount - discount, taxRate);
  return { discount, tax, total: amount - discount + tax };
}

export function ErpQuickCalculator({ onClose }: { readonly onClose: () => void }) {
  const [values, setValues] = useState(EMPTY);
  const amountRef = useRef<HTMLInputElement>(null);
  const result = calculate(values);
  const field = (name: keyof typeof EMPTY, label: string) => (
    <Field label={label} error={result.errors?.[name]} dense>
      <TextInput
        ref={name === 'amount' ? amountRef : undefined}
        tabIndex={0}
        autoComplete="off"
        inputMode="decimal"
        dir="ltr"
        placeholder={name === 'amount' ? '0.00' : '0'}
        className="h-9 tabular-nums pointer-coarse:h-11 pointer-coarse:text-base"
        value={values[name]}
        onChange={(event) => setValues({ ...values, [name]: event.currentTarget.value })}
      />
    </Field>
  );
  const canCopy = !result.errors && values.amount.trim() !== '';
  return (
    <div className="flex min-w-0 flex-col gap-3 p-3 text-sm text-ink">
      <h2 className="m-0 flex items-center gap-2 text-sm font-semibold">
        <CalculatorIcon aria-hidden="true" className="size-4 text-accent" />
        Quick calculator
      </h2>
      {field('amount', 'Amount')}
      <div className="grid grid-cols-2 items-start gap-2">
        {field('discount', 'Discount %')}
        {field('tax', 'Tax %')}
      </div>
      <dl
        className={cn(
          chromeText.sm,
          'm-0 flex flex-col gap-1.5 rounded-[var(--studio-control)] bg-panel2 p-2.5 text-ink2 tabular-nums',
        )}
      >
        <div className="flex items-center justify-between gap-2">
          <dt>Discount</dt>
          <dd dir="ltr" className="m-0">
            {result.errors
              ? '—'
              : `${result.discount ? '−' : ''}${formatDecimal(result.discount / 100)}`}
          </dd>
        </div>
        <div className="flex items-center justify-between gap-2">
          <dt>Tax after discount</dt>
          <dd dir="ltr" className="m-0">
            {result.errors ? '—' : `${result.tax ? '+' : ''}${formatDecimal(result.tax / 100)}`}
          </dd>
        </div>
        <div className="mt-1 flex flex-wrap items-center justify-between gap-1 border-t border-border-default pt-2 font-semibold text-ink">
          <dt>Total</dt>
          <dd className="m-0 flex items-center gap-1">
            <output aria-label="Total" dir="ltr" className="text-lg">
              {result.errors ? '—' : formatDecimal(result.total / 100)}
            </output>
            {canCopy && (
              <CopyButton
                key={result.total}
                label="Copy total"
                value={(result.total / 100).toFixed(2)}
                className="size-7 pointer-coarse:size-11"
              />
            )}
          </dd>
        </div>
      </dl>
      <div className="flex items-center justify-between gap-2">
        <Button
          tabIndex={0}
          variant="quiet"
          className="pointer-coarse:min-h-11"
          onClick={() => {
            setValues(EMPTY);
            amountRef.current?.focus();
          }}
        >
          <RotateCcwIcon aria-hidden="true" className="size-3.5" />
          Reset
        </Button>
        <Button tabIndex={0} className="pointer-coarse:min-h-11" onClick={onClose}>
          Close
        </Button>
      </div>
    </div>
  );
}
