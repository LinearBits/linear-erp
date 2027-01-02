import { useState } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel, dayOfInstant } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatMoney } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { LoadFailed } from '@erp/components/HubParts';
import { Sheet } from '@erp/components/Sheet';
import { guestName, partySize } from '../lib/labels';
import { RESERVATION_FIELDS, RESERVATION_REFS } from '../lib/statuses';
import { DepositPanel } from './DepositPanel';
import { InspectorBlock } from './InspectorBlock';

const SHOWN = 10;

/** Deposits still held for guests who cancelled or did not come: return or keep each. */
export function DepositsWaiting({ onChanged }: { readonly onChanged: () => void }) {
  const [open, setOpen] = useState<ErpRecord | null>(null);
  const currency = useErpCurrency();
  const waiting = useErpResource('entity:Reservation:deposits-waiting', (signal) =>
    listEntities('Reservation', {
      filter: { deposit_status: 'held', status: { $in: ['cancelled', 'no_show', 'completed'] } },
      sort: 'reservation_time',
      size: SHOWN,
      fields: RESERVATION_FIELDS,
      signal,
    }),
  );
  if (waiting.error && !waiting.data) {
    return (
      <LoadFailed
        bare
        title="Could not load the deposits waiting for a decision."
        error={waiting.error}
        onRetry={waiting.reload}
      />
    );
  }
  const rows = waiting.data?.items ?? [];
  const refs = useRefLabels(RESERVATION_REFS, rows);
  if (rows.length === 0 && !open) return null;
  const more = (waiting.data?.total ?? rows.length) - rows.length;
  return (
    <>
      {rows.length > 0 && (
        <InspectorBlock
          id="deposits-waiting"
          title="Deposits to return or keep"
          count={waiting.data?.total}
        >
          <ul className="m-0 flex list-none flex-col gap-1 p-0">
            {rows.map((record) => (
              <li key={String(record.id)}>
                <button
                  type="button"
                  tabIndex={0}
                  onClick={() => setOpen(record)}
                  className={cn(
                    focusRing,
                    chromeText.sm,
                    'flex w-full items-baseline gap-2 rounded-sm px-2 py-1 text-start text-ink hover:bg-[var(--eh-soft,var(--panel2))]',
                  )}
                >
                  <span className="min-w-0 flex-1 truncate">
                    {guestName(record, refs)}
                    <span className={cn(chromeText.xs, 'text-ink3')}>
                      {` · ${dayMediumLabel(dayOfInstant(record['reservation_time']) ?? '')} · party of ${partySize(record)}`}
                    </span>
                  </span>
                  <span className="erp-num">
                    {formatMoney(Number(record['deposit_amount']), currency)}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          {more > 0 && (
            <p className={cn(chromeText.xs, 'm-0 px-2 text-ink3')}>{`${formatCount(more)} more`}</p>
          )}
        </InspectorBlock>
      )}
      <Sheet
        open={open !== null}
        onClose={() => setOpen(null)}
        title={open ? guestName(open, refs) : 'Reservation'}
        subtitle="Deposit"
      >
        {open?.id && <DepositPanel key={open.id} recordId={open.id} onChanged={onChanged} />}
      </Sheet>
    </>
  );
}
