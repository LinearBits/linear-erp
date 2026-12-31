import { useMemo, useRef, useState } from 'react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { formatQuantity } from '@erp/kit/format';
import type { LinePicks } from '@erp/kit/trackingPicks';
import { callErpFunction } from '@erp-platform/api/client';
import { ErpFormError } from '@erp/components/ErpFormError';
import { errorText } from '../lib/errors';
import type { TillOrderResult } from '../lib/orderSlip';
import {
  collectLines,
  invalidateTillOrders,
  tillPayload,
  type TillOrder,
  type TillOrderRef,
} from '../lib/tillOrders';
import { useAttemptKey } from '../lib/usePos';
import { SheetForm } from './TillSheetParts';
import { UnitsSheet } from './UnitsSheet';
import { useLineUnits } from './useLineUnits';

/**
 * Hands over goods that are paid in full. The invoice is made now; goods told
 * apart by serial number or batch are chosen now, and the buyer's age is
 * checked now.
 */
export function CollectLayawaySheet({
  session,
  target,
  view,
  onClose,
  onDone,
}: {
  readonly session: ErpRecord;
  readonly target: TillOrderRef;
  readonly view: TillOrder;
  readonly onClose: () => void;
  readonly onDone: (result: TillOrderResult) => void;
}) {
  const attempt = useAttemptKey('collect-layaway');
  const [picks, setPicks] = useState<Readonly<Record<string, LinePicks>>>({});
  const [choosing, setChoosing] = useState<string | null>(null);
  const [ageChecked, setAgeChecked] = useState(false);
  const [busy, setBusy] = useState(false);
  const submittingRef = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const lines = useMemo(
    () => collectLines(view.lines).map((line) => ({ ...line, picks: picks[line.key] })),
    [view.lines, picks],
  );
  const units = useLineUnits({ lines, warehouseId: view.warehouse_id ?? '', online: true });
  const minAge = Math.max(
    0,
    ...view.lines.filter((line) => line.to_collect > 0).map((line) => line.min_age ?? 0),
  );
  const chosen = lines.find((line) => line.key === choosing);
  if (chosen)
    return (
      <UnitsSheet
        line={chosen}
        units={units}
        onPicks={(key, next) => setPicks((current) => ({ ...current, [key]: next }))}
        onClose={() => setChoosing(null)}
      />
    );

  const submit = async () => {
    if (submittingRef.current) return;
    const waiting = units.unsettled();
    if (waiting) return setChoosing(waiting.key);
    if (minAge > 0 && !ageChecked)
      return setError(`Check the buyer's ID first: some of these goods need an age of ${minAge}.`);
    submittingRef.current = true;
    setBusy(true);
    setError(null);
    try {
      const named = lines
        .filter((line) => line.tracks)
        .map((line) => ({ line: Number(line.key), ...units.payloadOf(line) }));
      const payload = {
        ...tillPayload(session, target),
        ...(named.length > 0 ? { units: named } : {}),
        ...(minAge > 0 ? { verified_age: minAge } : {}),
      };
      const out = await callErpFunction<{ invoice_number: string }>(
        'collectLayaway',
        payload,
        undefined,
        { idempotencyKey: attempt.keyFor(JSON.stringify(payload)) },
      );
      attempt.done();
      invalidateTillOrders();
      onDone({
        said: `Handed over. The invoice is ${out.invoice_number}.`,
        event: { kind: 'collected', invoiceNumber: out.invoice_number },
      });
    } catch (err) {
      units.reload();
      invalidateTillOrders();
      setError(errorText(err, 'The goods were not handed over. Try again.'));
    } finally {
      submittingRef.current = false;
      setBusy(false);
    }
  };

  return (
    <SheetForm
      onClose={onClose}
      title="Hand over the goods"
      subtitle={[view.order.number, view.order.customer_name].filter(Boolean).join(' · ')}
      submitLabel="Hand over"
      busy={busy}
      dirty={Object.keys(picks).length > 0}
      onSubmit={() => void submit()}
    >
      <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
        They are paid in full. Handing them over makes the invoice and takes them out of stock.
      </p>
      {error && <ErpFormError>{error}</ErpFormError>}
      <ul aria-label="Goods to hand over" className="m-0 flex list-none flex-col gap-2 p-0">
        {lines.map((line) => {
          const problem = units.problemOf(line);
          return (
            <li key={line.key} className="flex flex-wrap items-center gap-2">
              <span className="min-w-0 flex-1 basis-40">
                <span className={cn(chromeText.sm, 'block break-words text-ink')}>
                  {`${formatQuantity(line.quantity)} × ${line.name}`}
                </span>
                {line.tracks && (
                  <span
                    className={cn(
                      chromeText.xs,
                      'block break-words',
                      problem ? 'text-warn' : 'text-ink3',
                    )}
                  >
                    {problem ?? units.textOf(line)}
                  </span>
                )}
              </span>
              {line.tracks && (
                <Btn
                  size="sm"
                  aria-label={`${line.tracks === 'serial' ? 'Choose serial numbers' : 'Choose batches'} of ${line.name}`}
                  onClick={() => setChoosing(line.key)}
                >
                  {line.tracks === 'serial' ? 'Serial numbers' : 'Batches'}
                </Btn>
              )}
            </li>
          );
        })}
      </ul>
      {minAge > 0 && (
        <label
          className={cn(
            chromeText.sm,
            'flex min-h-11 items-center gap-2.5 rounded-md border border-edge px-3 py-2 text-ink',
          )}
        >
          <input
            type="checkbox"
            className="size-4"
            checked={ageChecked}
            onChange={(e) => setAgeChecked(e.target.checked)}
          />
          {`I checked the buyer is ${minAge} or older`}
        </label>
      )}
    </SheetForm>
  );
}
