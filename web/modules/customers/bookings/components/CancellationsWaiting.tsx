import { useState } from 'react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayMediumLabel, dayOfInstant } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpSection } from '@erp/components/PageKit';
import { Sheet } from '@erp/components/Sheet';
import { APPOINTMENT_FIELDS, APPOINTMENT_REFS } from '../lib/statuses';
import { appointmentLabel } from './AppointmentChip';
import { feeHeading, isNoShow } from '../lib/cancellation';
import { CancellationPanel } from './CancellationPanel';

const SHOWN = 10;

/**
 * Cancelled and missed bookings whose fee or refund nobody decided yet. Nothing
 * shows when there are none.
 */
export function CancellationsWaiting({ onChanged }: { readonly onChanged: () => void }) {
  const [open, setOpen] = useState<ErpRecord | null>(null);
  const waiting = useErpResource('entity:Appointment:cancellations-waiting', (signal) =>
    listEntities('Appointment', {
      filter: { cancellation_status: 'open' },
      sort: 'appointment_start',
      size: SHOWN,
      fields: APPOINTMENT_FIELDS,
      signal,
    }),
  );
  const rows = waiting.data?.items ?? [];
  const refs = useRefLabels(APPOINTMENT_REFS, rows);
  if (waiting.error && !waiting.data) {
    return (
      <LoadFailed
        quiet
        what="cancellations and no-shows waiting for a decision"
        error={waiting.error}
        onRetry={waiting.reload}
      />
    );
  }
  if (rows.length === 0 && !open) return null;
  const more = (waiting.data?.total ?? rows.length) - rows.length;
  return (
    <>
      {rows.length > 0 && (
        <ErpSection
          id="cancellations-waiting"
          title="Cancellations and no-shows to charge or refund"
          count={waiting.data?.total}
          landmark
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
                  <span className="min-w-0 flex-1 truncate">{appointmentLabel(record, refs)}</span>
                  <span className={cn(chromeText.xs, 'text-ink3')}>
                    {isNoShow(record) ? 'No-show' : 'Cancelled'}
                  </span>
                  <span className={cn(chromeText.xs, 'text-ink3')}>
                    {dayMediumLabel(dayOfInstant(record['appointment_start']) ?? '')}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          {more > 0 && (
            <p className={cn(chromeText.xs, 'm-0 px-2 text-ink3')}>{`${formatCount(more)} more`}</p>
          )}
        </ErpSection>
      )}
      <Sheet
        open={open !== null}
        onClose={() => setOpen(null)}
        title={open ? appointmentLabel(open, refs) : 'Appointment'}
        subtitle={feeHeading(open)}
      >
        {open?.id && <CancellationPanel key={open.id} recordId={open.id} onChanged={onChanged} />}
      </Sheet>
    </>
  );
}
