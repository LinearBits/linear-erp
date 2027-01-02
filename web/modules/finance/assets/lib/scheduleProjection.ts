import type { ErpRecord } from '@erp/kit/entity';
import { num, projectSchedule, type ScheduleProjection } from './depreciation';
import { entryMonth, fieldText } from './format';

/**
 * The projection the hub draws for a schedule, or null while it cannot be
 * drawn: no schedule or asset yet, or posted months the viewer may read that
 * have not arrived (projecting without them would show every month as still
 * to come). A viewer who may not read the posted months gets the plan.
 * `posted.entries` are the asset's entries: those of its other schedules are
 * already depreciated, so this schedule depreciates the cost they left, as
 * the server posts it.
 */
export function scheduleProjection(
  schedule: ErpRecord | undefined,
  asset: ErpRecord | undefined,
  posted: { readonly readable: boolean; readonly entries: readonly ErpRecord[] | undefined },
  /** Decimals of the company currency the ledger posts in. */
  decimals = 2,
): ScheduleProjection | null {
  if (!schedule || !asset || (posted.readable && !posted.entries)) return null;
  const entries = posted.readable ? (posted.entries ?? []) : [];
  const ofOther = (e: ErpRecord) => {
    const id = fieldText(e, 'schedule_id');
    return id !== '' && id !== schedule.id;
  };
  const scale = 10 ** decimals;
  const prior = entries.filter(ofOther).reduce((sum, e) => sum + num(e['amount']), 0);
  const cost = num(asset['purchase_cost']);
  return projectSchedule({
    method: fieldText(schedule, 'method') || 'straight_line',
    cost: prior > 0 ? Math.round((cost - prior) * scale) / scale : cost,
    salvage: num(schedule['salvage_value']),
    lifeMonths: num(schedule['useful_life_months']),
    startDate: fieldText(schedule, 'start_date'),
    closed:
      fieldText(schedule, 'status').toLowerCase() === 'posted' ||
      fieldText(asset, 'status').toLowerCase() === 'disposed',
    entries: entries
      .filter((e) => !ofOther(e))
      .map((e) => ({ month: entryMonth(e), amount: num(e['amount']) })),
    decimals,
  });
}
