import type { ErpTone } from '@erp/kit/entity';
import type { CellKind } from '../lib/attendance';

/** How each attendance cell reads on the month grids: its label and its tone dot. */
export const ATTENDANCE_KINDS: Readonly<Record<CellKind, { label: string; tone?: ErpTone }>> = {
  present: { label: 'Present', tone: 'good' },
  late: { label: 'Late', tone: 'warn' },
  half_day: { label: 'Half day', tone: 'accent' },
  on_leave: { label: 'On leave', tone: 'accent' },
  leave: { label: 'On approved leave', tone: 'accent' },
  absent: { label: 'Absent', tone: 'bad' },
  holiday: { label: 'Public holiday' },
  weekend: { label: 'Weekend' },
  none: { label: 'Not recorded' },
  future: { label: 'Ahead' },
  before_hire: { label: 'Before hire' },
};
