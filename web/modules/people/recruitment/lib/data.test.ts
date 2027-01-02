import { beforeEach, expect, it, vi } from 'vitest';
import { erpRequest, listEntities } from '@erp-platform/api/client';
import { fetchInterviewWsTicket, loadStageCounts } from './data';

vi.mock('@erp-platform/api/client', () => ({ erpRequest: vi.fn(), listEntities: vi.fn() }));
const read = vi.mocked(listEntities);
const page = { page: 1, size: 100, items: [], hasMore: false };

beforeEach(() => {
  read.mockReset();
  vi.mocked(erpRequest).mockReset();
});

it('reads the interview socket ticket from the ERP response envelope', async () => {
  const signal = new AbortController().signal;
  vi.mocked(erpRequest).mockResolvedValueOnce({ data: { ticket: 'interview-203' } });
  await expect(fetchInterviewWsTicket(signal)).resolves.toBe('interview-203');
  expect(erpRequest).toHaveBeenCalledWith(
    '/api/v1/plugins/recruitment/interview-canvas/ws-ticket',
    {
      method: 'POST',
      signal,
    },
  );
});

it('stays in snapshot mode when the response contains no usable ticket', async () => {
  vi.mocked(erpRequest).mockResolvedValueOnce({ data: { ticket: 123 } });
  await expect(fetchInterviewWsTicket()).resolves.toBe('');
});

it('counts all stages in one request and leaves absent stages at zero', async () => {
  const signal = new AbortController().signal;
  read.mockResolvedValueOnce({
    ...page,
    total: 10,
    groupCounts: { applied: 7, hired: 1, other: 2 },
  });
  expect(await loadStageCounts(signal)).toEqual({
    applied: 7,
    hired: 1,
    screening: 0,
    interview: 0,
    offer: 0,
    rejected: 0,
  });
  expect(read).toHaveBeenCalledTimes(1);
  expect(read).toHaveBeenCalledWith(
    'JobApplication',
    expect.objectContaining({ groupBy: 'status', signal }),
  );
});

it('uses exact filters when the grouped answer is incomplete', async () => {
  read.mockImplementation(async (_, params) =>
    params?.groupBy
      ? { ...page, total: 18, groupCounts: { applied: 8 } }
      : { ...page, total: params?.filter?.['status'] === 'applied' ? 8 : 2 },
  );
  expect(await loadStageCounts(new AbortController().signal)).toMatchObject({
    applied: 8,
    hired: 2,
  });
  expect(read).toHaveBeenCalledTimes(7);
});
