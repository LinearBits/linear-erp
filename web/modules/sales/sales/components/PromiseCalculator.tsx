import { useState } from 'react';
import { chromeText, cn, Field, TextInput } from '@linearbits/sdk/ui';
import { dayLongLabel, isIsoDay } from '@erp/kit/days';
import {
  availableBy,
  earliestPromise,
  formatPromiseQuantity as formatQuantity,
  requestedQuantity,
  type PromiseDay,
} from '../lib/orderPromising';

export function PromiseCalculator({
  asOf,
  timeline,
  stale,
}: {
  readonly asOf: string;
  readonly timeline: readonly PromiseDay[];
  readonly stale: boolean;
}) {
  const [asked, setAsked] = useState('');
  const [deadline, setDeadline] = useState('');
  const wanted = requestedQuantity(asked);
  const answer = wanted !== null && !stale ? earliestPromise(timeline, wanted) : undefined;
  const invalidDay = Boolean(deadline && (!isIsoDay(deadline) || deadline < asOf));
  const byDeadline = deadline && !invalidDay && !stale ? availableBy(timeline, deadline) : null;
  return (
    <>
      {stale && (
        <p className={cn(chromeText.sm, 'm-0 text-warn')}>
          A current, complete stock check is needed before promising a delivery.
        </p>
      )}
      <div className="grid gap-3 sm:grid-cols-2">
        <Field
          label="How many does the customer want?"
          error={
            asked.trim() && wanted === null
              ? 'Enter a positive quantity with up to four decimal places.'
              : undefined
          }
        >
          <TextInput
            aria-label="How many does the customer want?"
            inputMode="decimal"
            value={asked}
            disabled={stale}
            onChange={(event) => setAsked(event.target.value)}
          />
        </Field>
        <Field
          label="Requested delivery day"
          error={invalidDay ? 'Choose a day on or after the stock check.' : undefined}
        >
          <TextInput
            type="date"
            min={asOf}
            value={deadline}
            disabled={stale}
            onChange={(event) => setDeadline(event.target.value)}
          />
        </Field>
      </div>
      {byDeadline !== null && (
        <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
          {formatQuantity(byDeadline)} free on {dayLongLabel(deadline)}.
          {wanted !== null &&
            (wanted <= byDeadline
              ? ' The requested quantity is available.'
              : ` Short by ${formatQuantity(wanted - byDeadline)}.`)}
        </p>
      )}
      {answer !== undefined && wanted !== null && (
        <p role="status" className={cn(chromeText.sm, 'm-0 text-ink')}>
          {answer
            ? `${formatQuantity(wanted)} can be promised from ${dayLongLabel(answer)}.`
            : `${formatQuantity(wanted)} cannot be promised from what is in stock and on order.`}
        </p>
      )}
    </>
  );
}
