import { useRef } from 'react';
import { BanknoteIcon, CoinsIcon, RotateCcwIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { currencyDecimals, roundMoney } from '../lib/checkout';
import {
  countedTotal,
  denominationKey,
  denominationsFor,
  type DenominationCount,
} from '../lib/denominations';

/**
 * Interactive visual note & coin counter used in Open Till, Safe Drop / Cash
 * Movements, and Close Till. Click a denomination chip for +1 (Shift+click for
 * +5), or type the exact count directly; Enter advances straight to the next
 * denomination row without submitting the enclosing form.
 */
export function DenominationCounter({
  currency,
  count,
  onChange,
  compact = false,
}: {
  readonly currency: string | undefined;
  readonly count: DenominationCount;
  readonly onChange: (next: DenominationCount) => void;
  readonly compact?: boolean | undefined;
}) {
  const decimals = currencyDecimals(currency);
  const denoms = denominationsFor(currency);
  const inputs = useRef<(HTMLInputElement | null)[]>([]);
  const total = countedTotal(count, currency);
  const pieces = Object.values(count).reduce((sum, n) => sum + (n > 0 ? Math.floor(n) : 0), 0);

  const step = (key: string, delta: number) => {
    const current = Math.floor(count[key] ?? 0);
    const next = Math.max(0, current + delta);
    onChange({ ...count, [key]: next });
  };

  return (
    <div className="flex flex-col gap-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className={cn(chromeText.xs, 'font-medium text-ink2 tabular-nums')}>
          {pieces > 0
            ? `${pieces} ${pieces === 1 ? 'piece' : 'pieces'} · ${formatMoney(total, currency)}`
            : 'Tap notes/coins (+1, Shift+click +5) or type counts'}
        </span>
        {pieces > 0 && (
          <Btn
            size="xs"
            variant="quiet"
            icon={<RotateCcwIcon className="size-3" />}
            onClick={() => onChange({})}
          >
            Reset count
          </Btn>
        )}
      </div>
      <ul
        aria-label="Drawer count by denomination"
        className={cn(
          'm-0 grid list-none gap-1.5 p-0',
          compact ? 'grid-cols-2' : 'grid-cols-1 sm:grid-cols-2',
        )}
      >
        {denoms.map((value, index) => {
          const key = denominationKey(value);
          const n = Math.floor(count[key] ?? 0);
          const isCoin = value < 1;
          const lineTotal = roundMoney(value * n, decimals);
          return (
            <li
              key={key}
              className={cn(
                'flex items-center gap-1 rounded-[var(--radius)] border px-1.5 py-1 transition-colors',
                n > 0 ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]/50' : 'border-edge bg-panel',
              )}
            >
              <button
                type="button"
                tabIndex={0}
                onClick={(e) => step(key, e.shiftKey ? 5 : 1)}
                title={`Add ${formatMoney(value, currency)} (+1, Shift+click +5)`}
                className={cn(
                  chromeText.xs,
                  focusRing,
                  'erp-num inline-flex min-w-0 flex-1 items-center gap-1 rounded px-1 py-0.5 text-start font-medium text-ink hover:bg-panel2 active:scale-[0.97]',
                )}
              >
                {isCoin ? (
                  <CoinsIcon aria-hidden="true" className="size-3 shrink-0 text-ink3" />
                ) : (
                  <BanknoteIcon
                    aria-hidden="true"
                    className="size-3 shrink-0 text-[var(--eh-ink)]"
                  />
                )}
                <span className="whitespace-nowrap">{formatMoney(value, currency)}</span>
              </button>
              <input
                ref={(node) => {
                  inputs.current[index] = node;
                }}
                id={`denomination-${key}`}
                aria-label={`${formatMoney(value, currency)} count`}
                className={cn(INPUT_CLS, 'h-7 w-12 px-1.5 text-end text-xs tabular-nums')}
                inputMode="numeric"
                autoComplete="off"
                value={n ? String(n) : ''}
                placeholder="0"
                onChange={(e) => {
                  const next = Math.max(
                    0,
                    Math.floor(Number(e.target.value.replace(/\D/g, '')) || 0),
                  );
                  onChange({ ...count, [key]: next });
                }}
                onKeyDown={(e) => {
                  if (e.key !== 'Enter' || e.nativeEvent.isComposing) return;
                  e.preventDefault();
                  inputs.current[index + 1]?.focus();
                }}
              />
              {n > 0 && !compact && (
                <span className={cn(chromeText.xs, 'erp-num hidden text-ink3 sm:inline')}>
                  {formatMoney(lineTotal, currency)}
                </span>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

/** Quick preset float amounts (register default + common floats). */
export function FloatPresets({
  currency,
  defaultFloat,
  active,
  onPick,
}: {
  readonly currency: string | undefined;
  readonly defaultFloat?: number | undefined;
  readonly active: number | null;
  readonly onPick: (amount: number) => void;
}) {
  const candidates = [
    ...(defaultFloat !== undefined && defaultFloat > 0 ? [defaultFloat] : []),
    0,
    100,
    200,
    500,
  ];
  const unique = [...new Set(candidates)];
  return (
    <div role="group" aria-label="Quick float presets" className="flex flex-wrap gap-1.5">
      {unique.map((amount) => {
        const isDefault = defaultFloat !== undefined && defaultFloat > 0 && amount === defaultFloat;
        const selected = active !== null && active === amount;
        return (
          <button
            key={amount}
            type="button"
            tabIndex={0}
            aria-pressed={selected}
            onClick={() => onPick(amount)}
            className={cn(
              chromeText.xs,
              focusRing,
              'erp-num inline-flex min-h-7 items-center gap-1 rounded-full border px-2.5 font-medium transition-[color,background-color,border-color,transform] duration-150 active:scale-[0.97]',
              selected
                ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                : 'border-edge bg-panel text-ink2 hover:border-[var(--eh-line)] hover:text-ink',
            )}
          >
            {amount === 0 ? 'No float (0)' : formatMoney(amount, currency)}
            {isDefault && <span className="text-ink3">· Default</span>}
          </button>
        );
      })}
    </div>
  );
}
