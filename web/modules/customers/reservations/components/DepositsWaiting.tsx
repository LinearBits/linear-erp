import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel, dayOfInstant } from '@erp/kit/days';
import { formatCount, formatMoney } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { LoadFailed } from '@erp/components/HubParts';
import { guestName, partySize } from '../lib/labels';
import { RESERVATION_FIELDS } from '../statuses';
import { InspectorBlock } from './InspectorBlock';

const SHOWN = 10;
const NO_REFS: ReadonlyMap<string, string> = new Map();

/** Deposits still held for guests who cancelled or did not come: return or keep each. */
export function DepositsWaiting() {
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
  if (rows.length === 0) return null;
  const more = (waiting.data?.total ?? rows.length) - rows.length;
  return (
    <InspectorBlock
      id="deposits-waiting"
      title="Deposits to return or keep"
      count={waiting.data?.total}
    >
      <ul className="m-0 flex list-none flex-col gap-1 p-0">
        {rows.map((record) => (
          <li key={String(record.id)}>
            <Link
              to={`${erpModulePath('reservations', 'bookings')}?record=${encodeURIComponent(String(record.id))}`}
              className={cn(
                focusRing,
                chromeText.sm,
                'flex items-baseline gap-2 rounded-sm px-2 py-1 text-ink no-underline hover:bg-[var(--eh-soft,var(--panel2))]',
              )}
            >
              <span className="min-w-0 flex-1 truncate">
                {guestName(record, NO_REFS)}
                <span className={cn(chromeText.xs, 'text-ink3')}>
                  {` · ${dayMediumLabel(dayOfInstant(record['reservation_time']) ?? '')} · party of ${partySize(record)}`}
                </span>
              </span>
              <span className="erp-num">
                {formatMoney(Number(record['deposit_amount']), currency)}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      {more > 0 && (
        <p className={cn(chromeText.xs, 'm-0 px-2 text-ink3')}>{`${formatCount(more)} more`}</p>
      )}
    </InspectorBlock>
  );
}
