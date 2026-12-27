import { collectPages, type CollectedPages } from '@erp/kit/collectPages';
import type { ErpRecord } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { ENTRY_FIELDS } from './approvals';

const SHEETS_A_READ = 50;

/** The entries logged on the timesheets. */
export async function loadSheetEntries(
  sheetIds: readonly string[],
  signal: AbortSignal,
): Promise<CollectedPages<ErpRecord>> {
  const batches = Array.from({ length: Math.ceil(sheetIds.length / SHEETS_A_READ) }, (_, i) =>
    sheetIds.slice(i * SHEETS_A_READ, (i + 1) * SHEETS_A_READ),
  );
  const reads = await Promise.all(
    batches.map((ids) =>
      collectPages(
        (page, size) =>
          listEntities('TimesheetEntry', {
            page,
            size,
            sort: '-created_at',
            fields: ENTRY_FIELDS,
            filter: { timesheet_id: { $in: ids }, status: 'active' },
            signal,
          }),
        { maxPages: 10 },
      ),
    ),
  );
  return {
    items: reads.flatMap((read) => read.items),
    total: reads.reduce((sum, read) => sum + read.total, 0),
    truncated: reads.some((read) => read.truncated),
  };
}
