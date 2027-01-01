import { useId, useState } from 'react';
import { chromeText, cn, focusRing, Btn, TextInput } from '@linearbits/sdk/ui';
import { formatQuantity } from '@erp/kit/format';
import { ErpDialog } from '@erp/components/ErpDialog';
import { Segments } from '@erp/components/Segments';
import { parseAmount, roundMoney } from '../lib/checkout';
import { pressPad } from '../lib/keypad';
import { formatMeasure, quantityWorth, roundMeasure, type MeasuredUnit } from '../lib/measured';
import { NumberPad } from './NumberPad';

type Mode = 'small' | 'unit' | 'money';

const FRACTIONS: Readonly<Record<string, string>> = { '0.125': '⅛', '0.25': '¼', '0.5': '½' };

/**
 * Asks how much of a weighed product the shopper takes: one tap on a usual
 * amount, a weight read off the scale, or how much money it should come to.
 */
export function WeightSheet({
  name,
  unit,
  unitPrice,
  quantity,
  inStock,
  currency,
  decimals,
  money,
  onApply,
  onClose,
}: {
  readonly name: string;
  readonly unit: MeasuredUnit;
  /** What one unit costs; undefined while the price is not known. */
  readonly unitPrice: number | undefined;
  /** The quantity on the line being changed; undefined when adding. */
  readonly quantity?: number | undefined;
  readonly inStock?: number | undefined;
  readonly currency: string;
  readonly decimals: number;
  readonly money: (n: number) => string;
  readonly onApply: (quantity: number) => void;
  readonly onClose: () => void;
}) {
  const formId = useId();
  const [mode, setMode] = useState<Mode>(unit.small ? 'small' : 'unit');
  const [text, setText] = useState('');
  const editing = quantity !== undefined;
  const places = mode === 'small' ? 0 : mode === 'money' ? decimals : 3;
  const typed = parseAmount(text, places);
  const amount =
    typed === null || typed <= 0
      ? 0
      : mode === 'money'
        ? quantityWorth(typed, unitPrice)
        : roundMeasure(mode === 'small' && unit.small ? typed / unit.small.per : typed);
  const worth = (q: number) =>
    unitPrice === undefined ? '' : money(roundMoney(q * unitPrice, decimals));
  const verb = editing ? 'Change to' : 'Add';
  const inputLabel =
    mode === 'money'
      ? `Amount in ${currency || 'money'}`
      : `Amount in ${mode === 'small' && unit.small ? unit.small.label : unit.id}`;

  return (
    <ErpDialog
      open
      size="medium"
      hue="emerald"
      onClose={onClose}
      title={name}
      subtitle={[
        unitPrice === undefined ? '' : `${money(unitPrice)} per ${unit.id}`,
        editing ? `Now ${formatMeasure(quantity, unit)}` : '',
        inStock === undefined ? '' : `${formatQuantity(inStock)} ${unit.id} in stock`,
      ]
        .filter(Boolean)
        .join(' · ')}
      footer={
        <>
          <Btn variant="quiet" className="min-h-11" onClick={onClose}>
            Cancel
          </Btn>
          <Btn
            variant="primary"
            type="submit"
            form={formId}
            disabled={amount <= 0}
            className="min-h-11 flex-1 justify-center"
          >
            {amount > 0
              ? `${verb} ${formatMeasure(amount, unit)}${worth(amount) ? ` · ${worth(amount)}` : ''}`
              : verb === 'Add'
                ? 'Add to the order'
                : 'Change'}
          </Btn>
        </>
      }
    >
      <form
        id={formId}
        className="flex flex-col gap-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (amount > 0) onApply(amount);
        }}
      >
        <div role="group" aria-label="Usual amounts" className="grid grid-cols-3 gap-2">
          {unit.presets.map((preset) => (
            <button
              tabIndex={0}
              key={preset}
              type="button"
              onClick={() => onApply(preset)}
              className={cn(
                focusRing,
                'flex min-h-16 flex-col items-center justify-center gap-0.5 rounded-[var(--radius)] border border-edge bg-panel px-2 py-1.5 transition-colors hover:border-[var(--eh-line)] hover:bg-[var(--eh-soft)] motion-reduce:transition-none',
              )}
            >
              <span className={cn(chromeText.title, 'text-ink')}>
                {formatMeasure(preset, unit)}
              </span>
              <span className={cn(chromeText.xs, 'text-ink2')}>
                {[
                  FRACTIONS[String(preset)] ? `${FRACTIONS[String(preset)]} ${unit.id}` : '',
                  worth(preset),
                ]
                  .filter(Boolean)
                  .join(' · ')}
              </span>
            </button>
          ))}
        </div>
        <div className="flex flex-col gap-2">
          <Segments<Mode>
            label="Type the amount in"
            value={mode}
            onChange={(next) => {
              setMode(next);
              setText('');
            }}
            options={[
              ...(unit.small ? [{ value: 'small' as const, label: unit.small.label }] : []),
              { value: 'unit', label: unit.id },
              ...(unitPrice !== undefined && unitPrice > 0
                ? [{ value: 'money' as const, label: `${currency || 'Money'} worth` }]
                : []),
            ]}
          />
          <TextInput
            aria-label={inputLabel}
            inputMode="none"
            autoComplete="off"
            autoFocus
            value={text}
            placeholder="0"
            onChange={(event) => setText(event.target.value)}
            className="h-14 text-center text-2xl font-semibold tabular-nums"
          />
          <p role="status" className={cn(chromeText.sm, 'min-h-5 text-center text-ink2')}>
            {amount > 0 && mode === 'money'
              ? `${formatMeasure(amount, unit)} comes to ${worth(amount)}`
              : amount > 0 && worth(amount)
                ? `Comes to ${worth(amount)}`
                : ''}
          </p>
          <NumberPad
            label="Number pad"
            decimals={mode !== 'small'}
            onKey={(key) => setText((current) => pressPad(current, key, places))}
          />
        </div>
      </form>
    </ErpDialog>
  );
}
