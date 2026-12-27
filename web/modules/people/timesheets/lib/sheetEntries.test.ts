import { afterEach, describe, expect, it, vi } from 'vitest';
import { listEntities } from '@erp-platform/api/client';
import { loadSheetEntries } from './sheetEntries';

vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn() }));
const listed = vi.mocked(listEntities);
afterEach(() => listed.mockReset());

describe('loadSheetEntries', () => {
  it('asks the server for the entries of the timesheets, not the newest of the company', async () => {
    listed.mockResolvedValue({
      items: [{ id: 'n1', timesheet_id: 't1' }],
      total: 1,
      page: 1,
      size: 200,
      hasMore: false,
    });
    const read = await loadSheetEntries(['t1'], new AbortController().signal);
    expect(read).toEqual({ items: [{ id: 'n1', timesheet_id: 't1' }], total: 1, truncated: false });
    expect(listed.mock.calls[0]?.[1]?.filter).toEqual({
      timesheet_id: { $in: ['t1'] },
      status: 'active',
    });
  });

  it('reads many timesheets in batches and joins them', async () => {
    listed.mockImplementation(async (_entity, params) => {
      const ids = (params?.filter?.['timesheet_id'] as { readonly $in: readonly string[] }).$in;
      const items = ids.map((id) => ({ id: `n-${id}`, timesheet_id: id }));
      return { items, total: items.length, page: 1, size: 200, hasMore: false };
    });
    const ids = Array.from({ length: 120 }, (_, i) => `t${i}`);
    const read = await loadSheetEntries(ids, new AbortController().signal);
    expect(listed.mock.calls.length).toBeGreaterThan(1);
    expect(read.items.map((e) => e['timesheet_id'])).toEqual(ids);
    expect(read.total).toBe(120);
  });

  it('asks for nothing without a timesheet', async () => {
    expect(await loadSheetEntries([], new AbortController().signal)).toEqual({
      items: [],
      total: 0,
      truncated: false,
    });
    expect(listed).not.toHaveBeenCalled();
  });
});
