import { describe, expect, it } from 'vitest';
import { approvalNotice, ENTRY_BATCH, inEntryBatches } from './approval';

describe('approvalNotice', () => {
  it('reports success when the server refused nothing', () => {
    expect(approvalNotice({ results: [{ ok: true }, { ok: true }], failed: 0 }, 2)).toEqual({
      text: 'Approved 2 pending commission entries.',
      tone: 'success',
    });
    expect(approvalNotice(null, 1)).toEqual({
      text: 'Approved 1 pending commission entry.',
      tone: 'success',
    });
  });

  it('warns with the first reason when some entries were refused', () => {
    expect(
      approvalNotice(
        {
          results: [
            { ok: true },
            { ok: false, error: 'Approving your own adjustment needs a reason.' },
            { ok: true },
          ],
        },
        3,
      ),
    ).toEqual({
      text: 'Approved 2 pending commission entries. 1 entry was refused. Approving your own adjustment needs a reason.',
      tone: 'warn',
    });
  });

  it('counts refusals reported only as a failed total', () => {
    expect(approvalNotice({ failed: 2 }, 5)).toEqual({
      text: 'Approved 3 pending commission entries. 2 entries were refused.',
      tone: 'warn',
    });
  });

  it('is an error when every entry was refused', () => {
    expect(
      approvalNotice({ results: [{ ok: false, error: 'Locked period.' }], failed: 1 }, 1),
    ).toEqual({ text: 'Could not approve 1 pending entry. Locked period.', tone: 'error' });
  });
});

describe('inEntryBatches', () => {
  it('calls with at most ENTRY_BATCH ids and adds up the refusals', async () => {
    const ids = Array.from({ length: 2 * ENTRY_BATCH + 1 }, (_, i) => `e-${i}`);
    const sizes: number[] = [];
    const response = await inEntryBatches(ids, async (batch) => {
      sizes.push(batch.length);
      return { results: [{ ok: false, error: 'Locked period.' }], failed: 1 };
    });
    expect(sizes).toEqual([ENTRY_BATCH, ENTRY_BATCH, 1]);
    expect(response.failed).toBe(3);
    expect(response.results).toHaveLength(3);
  });
});
