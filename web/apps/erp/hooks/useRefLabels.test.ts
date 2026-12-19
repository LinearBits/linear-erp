import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fetchEntitiesById } from '@erp-platform/api/client';
import { canViewEntityWithParents } from '@erp/platform/parentPermissions';
import { UNAVAILABLE_LABEL, loadRefLabels } from './useRefLabels';

vi.mock('@erp-platform/api/client', () => ({ fetchEntitiesById: vi.fn() }));

const plan = [['Customer', ['c1']]] as const;
const failure = (status: number) => Object.assign(new Error('failed'), { status });

beforeEach(() => {
  vi.mocked(fetchEntitiesById).mockReset();
});

describe('loadRefLabels', () => {
  it('reads again after a failure that may pass, and labels the records', async () => {
    vi.mocked(fetchEntitiesById)
      .mockRejectedValueOnce(failure(0))
      .mockResolvedValueOnce([{ id: 'c1', name: 'Nile Coffee' }]);
    expect([...(await loadRefLabels(plan))]).toEqual([['c1', 'Nile Coffee']]);
    expect(fetchEntitiesById).toHaveBeenCalledTimes(2);
  });

  it('rejects when the read keeps failing, so no empty result is cached as the answer', async () => {
    vi.mocked(fetchEntitiesById).mockRejectedValue(failure(503));
    await expect(loadRefLabels(plan)).rejects.toThrow('failed');
  });

  it('leaves a type the viewer may not read unlabelled without asking twice', async () => {
    vi.mocked(fetchEntitiesById).mockRejectedValue(failure(403));
    expect((await loadRefLabels(plan)).size).toBe(0);
    expect(fetchEntitiesById).toHaveBeenCalledTimes(1);
  });

  it('names a referenced record the read no longer returns as deleted', async () => {
    vi.mocked(fetchEntitiesById).mockResolvedValue([{ id: 'c1', name: 'Nile Coffee' }]);
    const labels = await loadRefLabels([['Customer', ['c1', 'c2']]]);
    expect([...labels]).toEqual([
      ['c1', 'Nile Coffee'],
      ['c2', UNAVAILABLE_LABEL],
    ]);
  });
});

describe('canViewEntityWithParents', () => {
  it('denies Department when only employee:view is granted, while allowing parent-backed LeaveType', () => {
    const perms = { employee: { view: true } };
    expect(canViewEntityWithParents(perms, 'Department')).toBe(false);
    expect(canViewEntityWithParents(perms, 'LeaveType')).toBe(true);
    expect(canViewEntityWithParents({ department: { view: true } }, 'Department')).toBe(true);
  });

  it('allows any entity for wildcard admin permissions', () => {
    expect(canViewEntityWithParents({ '*': { '*': true } }, 'Department')).toBe(true);
  });
});
