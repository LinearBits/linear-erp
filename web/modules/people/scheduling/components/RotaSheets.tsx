import { dayRangeLabel } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { QuickActionSheet } from '@erp/components/QuickActionSheet';
import { SCHEDULE_ACTIONS, SHIFT_ACTIONS } from '../lib/actions';
import { scheduleLink, shiftLink } from '../lib/paths';
import { SCHEDULE_SHEET, scheduleName, SHIFT_SHEET, shiftSpan } from '../lib/rotaView';

/** The quick actions of the shift a rota card opened (cancel, open the record). */
export function ShiftSheet({
  shift,
  names,
  onClose,
}: {
  readonly shift: ErpRecord | null;
  readonly names: ReadonlyMap<string, string>;
  readonly onClose: () => void;
}) {
  return (
    <QuickActionSheet
      record={shift}
      entity="Shift"
      onClose={onClose}
      title={shift ? (names.get(String(shift['employee_id'])) ?? 'Shift') : 'Shift'}
      subtitle={shift ? shiftSpan(shift) : undefined}
      fields={SHIFT_SHEET}
      refLabels={names}
      actions={SHIFT_ACTIONS}
      resource="shifts"
      onDone={() => invalidateErpResources('entity:Shift:')}
      recordLink={shift?.id ? { to: shiftLink(shift.id), label: 'Open the shift' } : undefined}
    />
  );
}

/** The chosen schedule's publish and cancel steps; both move its shifts too. */
export function ScheduleSheet({
  schedule,
  open,
  names,
  onClose,
}: {
  readonly schedule: ErpRecord | undefined;
  readonly open: boolean;
  readonly names: ReadonlyMap<string, string>;
  readonly onClose: () => void;
}) {
  return (
    <QuickActionSheet
      record={open && schedule ? schedule : null}
      entity="Schedule"
      onClose={onClose}
      title={scheduleName(schedule)}
      subtitle={
        schedule
          ? dayRangeLabel(
              String(schedule['start_date']).slice(0, 10),
              String(schedule['end_date']).slice(0, 10),
            )
          : undefined
      }
      fields={SCHEDULE_SHEET}
      refLabels={names}
      actions={SCHEDULE_ACTIONS}
      resource="schedules"
      onDone={() => {
        invalidateErpResources('entity:Schedule:');
        invalidateErpResources('entity:Shift:');
      }}
      recordLink={
        schedule?.id ? { to: scheduleLink(schedule.id), label: 'Open the schedule' } : undefined
      }
    />
  );
}
