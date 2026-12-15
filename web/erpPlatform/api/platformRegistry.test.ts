import { afterEach, describe, expect, it, vi } from 'vitest';
import { listPlatformEntities } from './client';
import {
  fetchPlatformWorkflowTemplates,
  fetchPlatformLogicTemplates,
  fetchPlatformSystemSettings,
} from './platformApi';

vi.mock('./client', () => ({ listPlatformEntities: vi.fn() }));
const load = vi.mocked(listPlatformEntities);
const page = (ids: string[], page: number, total: number, hasMore = false) => ({
  items: ids.map((id) => ({ id })),
  page,
  total,
  size: 100,
  hasMore,
});
afterEach(() => load.mockReset());

describe('Registry pagination', () => {
  it.each([
    ['PlatformWorkflowTemplate', fetchPlatformWorkflowTemplates],
    ['PlatformLogicTemplate', fetchPlatformLogicTemplates],
    ['SystemSetting', fetchPlatformSystemSettings],
  ] as const)('reads every page of %s using exact counts', async (entity, fetchRows) => {
    const signal = new AbortController().signal;
    load
      .mockResolvedValueOnce(
        page(
          Array.from({ length: 100 }, (_, i) => String(i)),
          1,
          101,
        ),
      )
      .mockResolvedValueOnce(page(['100'], 2, 101));
    const rows = await fetchRows(signal);
    expect(rows).toHaveLength(101);
    expect(rows[100]?.['id']).toBe('100');
    expect(load).toHaveBeenNthCalledWith(2, entity, { page: 2, size: 100, signal });
  });

  it('uses hasMore and stops when the server repeats a page', async () => {
    load
      .mockResolvedValueOnce(page(['same'], 1, 1, true))
      .mockResolvedValueOnce(page(['same'], 2, 1, true));
    await expect(fetchPlatformWorkflowTemplates()).rejects.toThrow('remaining records');
    expect(load).toHaveBeenCalledTimes(2);
  });

  it('does not issue another read after cancellation', async () => {
    const controller = new AbortController();
    load.mockImplementationOnce(async () => {
      controller.abort();
      return page(['one'], 1, 2, true);
    });
    await expect(fetchPlatformLogicTemplates(controller.signal)).rejects.toMatchObject({
      name: 'AbortError',
    });
    expect(load).toHaveBeenCalledOnce();
  });
});
