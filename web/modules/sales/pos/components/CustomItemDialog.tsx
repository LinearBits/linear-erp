import { useId, useState, type FormEvent } from 'react';
import { MinusIcon, PlusCircleIcon, PlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, focusRing, TextInput } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpFormError } from '@erp/components/ErpFormError';
import { customCartLine, type CartLine } from '../lib/cart';
import { currencyDecimals, parseAmount } from '../lib/checkout';

const PRESETS = [
  'Delivery fee',
  'Gift wrap',
  'Alteration',
  'Service fee',
  'Misc item',
] as const;

/**
 * Compact dialog for adding an open-price custom line or ad-hoc fee directly
 * to the POS cart (backed by `is_custom` + `SYS-CUSTOM-ITEM` in Go checkout).
 */
export function CustomItemDialog({
  open,
  currency,
  defaultTaxRate,
  onAdd,
  onClose,
}: {
  readonly open: boolean;
  readonly currency: string;
  readonly defaultTaxRate: number | null;
  readonly onAdd: (line: CartLine) => void;
  readonly onClose: () => void;
}) {
  const formId = useId();
  const decimals = currencyDecimals(currency);
  const [name, setName] = useState('');
  const [priceDraft, setPriceDraft] = useState('');
  const [qty, setQty] = useState(1);
  const [taxable, setTaxable] = useState(true);
  const [note, setNote] = useState('');
  const [error, setError] = useState<string | null>(null);

  const parsedPrice = parseAmount(priceDraft, decimals);
  const lineTotal = parsedPrice !== null && parsedPrice > 0 ? parsedPrice * qty : 0;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const cleanName = name.trim();
    if (!cleanName) {
      setError('Enter a description for the custom item.');
      return;
    }
    if (parsedPrice === null || parsedPrice <= 0) {
      setError('Enter a valid price above zero.');
      return;
    }
    setError(null);
    onAdd(
      customCartLine({
        name: cleanName,
        unitPrice: parsedPrice,
        quantity: qty,
        taxable,
        tax: taxable && defaultTaxRate !== null ? { rate: defaultTaxRate, category: '' } : { rate: 0, category: '' },
        note: note.trim() || undefined,
      }),
    );
    onClose();
  };

  return (
    <ErpDialog
      open={open}
      onClose={onClose}
      size="small"
      hue="emerald"
      title="Add custom item"
      subtitle="Open-price item or ad-hoc service fee"
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] bg-[var(--eh-soft)] text-[var(--eh-ink)]">
          <PlusCircleIcon className="size-4" aria-hidden="true" />
        </span>
      }
      footer={
        <>
          <ErpDialogCancel>Cancel</ErpDialogCancel>
          <Btn variant="primary" type="submit" form={formId}>
            {lineTotal > 0 ? `Add · ${formatMoney(lineTotal, currency)}` : 'Add to cart'}
          </Btn>
        </>
      }
    >
      <form id={formId} onSubmit={submit} noValidate className="flex flex-col gap-3">
        {error && <ErpFormError>{error}</ErpFormError>}

        <div className="flex flex-wrap gap-1.5" role="group" aria-label="Quick presets">
          {PRESETS.map((preset) => (
            <button
              key={preset}
              type="button"
              onClick={() => {
                setName(preset);
                setError(null);
              }}
              className={cn(
                chromeText.xs,
                focusRing,
                'h-7 rounded-full border px-2.5 font-medium transition-colors active:scale-[0.97]',
                name === preset
                  ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                  : 'border-edge bg-panel2/50 text-ink2 hover:border-[var(--eh-line)] hover:text-ink',
              )}
            >
              {preset}
            </button>
          ))}
        </div>

        <Field dense label="Description" required>
          <TextInput
            autoFocus
            autoComplete="off"
            placeholder="e.g. Same-day courier delivery"
            value={name}
            onChange={(e) => {
              setName(e.target.value);
              setError(null);
            }}
          />
        </Field>

        <div className="grid grid-cols-[1fr_auto] gap-2.5">
          <Field dense label="Unit price" required>
            <TextInput
              inputMode="decimal"
              autoComplete="off"
              placeholder={formatMoney(0, currency)}
              value={priceDraft}
              onChange={(e) => {
                setPriceDraft(e.target.value);
                setError(null);
              }}
            />
          </Field>
          <Field dense label="Qty">
            <div className="inline-flex h-9 items-center rounded-[var(--radius)] border border-edge bg-panel">
              <button
                type="button"
                aria-label="Decrease quantity"
                onClick={() => setQty((q) => Math.max(1, q - 1))}
                className={cn(focusRing, 'grid size-8 place-items-center text-ink2 hover:text-ink')}
              >
                <MinusIcon className="size-3.5" />
              </button>
              <span className={cn(chromeText.sm, 'min-w-7 text-center font-semibold tabular-nums')}>
                {qty}
              </span>
              <button
                type="button"
                aria-label="Increase quantity"
                onClick={() => setQty((q) => Math.min(999, q + 1))}
                className={cn(focusRing, 'grid size-8 place-items-center text-ink2 hover:text-ink')}
              >
                <PlusIcon className="size-3.5" />
              </button>
            </div>
          </Field>
        </div>

        <div className="flex items-center justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2/40 px-3 py-2">
          <div>
            <p className={cn(chromeText.xs, 'm-0 font-medium text-ink')}>Apply store tax</p>
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              {taxable
                ? defaultTaxRate !== null
                  ? `Taxed at ${defaultTaxRate}%`
                  : 'Taxed at store default rate'
                : 'Zero-rated (non-taxable)'}
            </p>
          </div>
          <button
            type="button"
            role="switch"
            aria-checked={taxable}
            onClick={() => setTaxable((v) => !v)}
            className={cn(
              chromeText.xs,
              focusRing,
              'h-7 rounded-full border px-3 font-semibold transition-colors',
              taxable
                ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                : 'border-edge bg-panel text-ink3',
            )}
          >
            {taxable ? 'Taxable' : 'Tax-free'}
          </button>
        </div>

        <Field dense label="Optional note">
          <TextInput
            autoComplete="off"
            placeholder="Shown on receipt line…"
            value={note}
            onChange={(e) => setNote(e.target.value)}
          />
        </Field>
      </form>
    </ErpDialog>
  );
}
