import { useState } from 'react';
import { Btn, chromeText, cn, Field, Skeleton, TextInput } from '@linearbits/sdk/ui';
import { formatMoney } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ErpDialog } from '@erp/components/ErpDialog';
import { Segments } from '@erp/components/Segments';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { splitCheckBySeat } from '../lib/posHospitalityApi';
import type { SplitCheckItem } from '../lib/splitCheck';

/**
 * Splits the cart by seat or evenly across guests. The shares are worked out
 * from the cart's own net and tax per line, so they add up to the sale total.
 */
export function SplitCheckSheet({
  items,
  currency,
  pricesIncludeTax,
  onPayShare,
  onClose,
}: {
  /** The priced cart (`splitCheckItems`); null while prices are still loading. */
  readonly items: readonly SplitCheckItem[] | null;
  readonly currency: string;
  readonly pricesIncludeTax: boolean;
  readonly onPayShare?: ((amount: number) => void) | undefined;
  readonly onClose: () => void;
}) {
  const money = (n: number) => formatMoney(n, currency || undefined);
  const [mode, setMode] = useState<'by_seat' | 'even'>('by_seat');
  const [ways, setWays] = useState('2');
  const guests = Math.min(100, Math.max(2, Math.floor(Number(ways) || 2)));

  const split = useErpResource(
    items && items.length > 0
      ? `pos:split:${mode}:${mode === 'even' ? guests : ''}:${pricesIncludeTax ? 'incl' : 'excl'}:${items
          .map((item) => `${item.seat_number}:${item.unit_price}@${item.tax_rate}`)
          .join(',')}`
      : null,
    (signal) =>
      splitCheckBySeat(
        { currency, mode, seats: guests, pricesIncludeTax, items: items ?? [] },
        signal,
      ),
  );
  const pending = !items || (split.loading && !split.data);

  return (
    <ErpDialog
      open
      size="medium"
      hue="emerald"
      onClose={onClose}
      title="Split check"
      subtitle="Calculate separate guest checks by seat or evenly."
      footer={
        <Btn variant="primary" onClick={onClose}>
          Done
        </Btn>
      }
    >
      <div className="flex flex-col gap-3">
        <Segments<'by_seat' | 'even'>
          label="Split method"
          value={mode}
          onChange={setMode}
          options={[
            { value: 'by_seat', label: 'By seat' },
            { value: 'even', label: 'Evenly' },
          ]}
        />
        {mode === 'even' && (
          <Field
            label="Number of guests"
            hint="Between 2 and 100."
            error={
              ways.trim() !== '' && Number(ways) !== guests
                ? `Enter a whole number from 2 to 100. The shares below are for ${guests}.`
                : undefined
            }
          >
            <TextInput
              inputMode="numeric"
              value={ways}
              onChange={(e) => setWays(e.target.value)}
              className="w-28"
            />
          </Field>
        )}
        {split.error && (
          <LoadFailed quiet what="the split" error={split.error} onRetry={split.reload} />
        )}
        {pending
          ? !split.error && <Skeleton className="h-32 w-full" ariaLabel="Calculating split check" />
          : split.data && (
              <>
                <ul className="flex flex-col divide-y divide-edge rounded-lg border border-edge">
                  {split.data.seats.map((seat) => (
                    <li
                      key={seat.seat_number}
                      className="flex items-center justify-between gap-3 p-3"
                    >
                      <div>
                        <p className={cn(chromeText.sm, 'font-semibold text-ink')}>
                          {mode === 'even'
                            ? `Guest ${seat.seat_number}`
                            : `Seat ${seat.seat_number}`}
                        </p>
                        <p className={cn(chromeText.xs, 'text-ink3')}>
                          Subtotal {money(seat.subtotal)} · Tax {money(seat.tax)}
                        </p>
                      </div>
                      <div className="flex items-center gap-2">
                        <span className={cn(chromeText.title, 'erp-num font-semibold text-ink')}>
                          {money(seat.total)}
                        </span>
                        {onPayShare && seat.total > 0 && (
                          <Btn
                            size="xs"
                            variant="ghost"
                            aria-label={`Pay share of ${money(seat.total)} for ${
                              mode === 'even' ? 'guest' : 'seat'
                            } ${seat.seat_number}`}
                            onClick={() => onPayShare(seat.total)}
                          >
                            Pay share
                          </Btn>
                        )}
                      </div>
                    </li>
                  ))}
                </ul>
                <p
                  className={cn(
                    chromeText.sm,
                    'flex items-center justify-between gap-3 px-3 text-ink2',
                  )}
                >
                  <span>Check total</span>
                  <span className="erp-num font-semibold text-ink">{money(split.data.total)}</span>
                </p>
              </>
            )}
      </div>
    </ErpDialog>
  );
}
