import { callForRecord } from '@erp/components/entityActions';
import type { ErpActionInput, ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

/** Publishing or cancelling a schedule moves its shifts, so their lists re-read. */
function withShifts(fn: string) {
  const call = callForRecord(fn);
  return async (record: ErpRecord, input: ErpActionInput) => {
    await call(record, input);
    invalidateErpResources('entity:Shift:');
  };
}

export const SHIFT_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'cancel',
    label: 'Cancel shift',
    from: ['published'],
    danger: true,
    confirm: 'The employee no longer works this shift.',
    run: callForRecord('cancelShift'),
    done: 'Shift cancelled',
  },
];

export const SCHEDULE_ACTIONS: readonly ErpEntityAction[] = [
  {
    id: 'publish',
    label: 'Publish',
    from: ['draft'],
    confirm: 'Publishes the schedule and all its shifts to their employees.',
    run: withShifts('publishSchedule'),
    done: 'Schedule published to its employees',
  },
  {
    id: 'cancel',
    label: 'Cancel schedule',
    from: ['draft', 'published'],
    danger: true,
    confirm: 'Cancels the schedule and every shift on it.',
    run: withShifts('cancelSchedule'),
    done: 'Schedule cancelled',
  },
];
