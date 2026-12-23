import { Link } from 'react-router-dom';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { dayMediumLabel, dayOfInstant } from '@erp/kit/days';
import { formatCount } from '@erp/kit/format';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpSection } from '@erp/components/PageKit';
import { APPOINTMENT_FIELDS, APPOINTMENT_REFS } from '../statuses';
import { appointmentLabel } from './AppointmentChip';

const SHOWN = 10;

/** Cancelled bookings whose fee or refund nobody decided yet. Nothing shows when there are none. */
export function CancellationsWaiting() {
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
        what="cancellations waiting for a decision"
        error={waiting.error}
        onRetry={waiting.reload}
      />
    );
  }
  if (rows.length === 0) return null;
  const more = (waiting.data?.total ?? rows.length) - rows.length;
  return (
    <ErpSection
      id="cancellations-waiting"
      title="Cancellations to charge or refund"
      count={waiting.data?.total}
      landmark
    >
      <ul className="m-0 flex list-none flex-col gap-1 p-0">
        {rows.map((record) => (
          <li key={String(record.id)}>
            <Link
              to={`${erpModulePath('bookings', 'appointments')}?record=${encodeURIComponent(String(record.id))}`}
              className={cn(
                focusRing,
                chromeText.sm,
                'flex items-baseline gap-2 rounded-sm px-2 py-1 text-ink no-underline hover:bg-[var(--eh-soft,var(--panel2))]',
              )}
            >
              <span className="min-w-0 flex-1 truncate">{appointmentLabel(record, refs)}</span>
              <span className={cn(chromeText.xs, 'text-ink3')}>
                {dayMediumLabel(dayOfInstant(record['appointment_start']) ?? '')}
              </span>
            </Link>
          </li>
        ))}
      </ul>
      {more > 0 && (
        <p className={cn(chromeText.xs, 'm-0 px-2 text-ink3')}>{`${formatCount(more)} more`}</p>
      )}
    </ErpSection>
  );
}
