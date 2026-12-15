import { afterEach, describe, expect, it, vi } from 'vitest';

const callErpFunction = vi.fn(async (..._args: unknown[]): Promise<unknown> => ({ items: [] }));
const updateEntity = vi.fn(async (..._args: unknown[]) => ({}));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
  updateEntity: (...args: unknown[]) => updateEntity(...args),
}));
vi.mock('@erp/components/entityActions', () => ({ saveStatus: () => vi.fn() }));

import { refSource } from '@erp/kit/refSources';
import { tasksSurface } from './tasks';

const assign = tasksSurface.actions?.find((a) => a.id === 'assign');

afterEach(() => {
  callErpFunction.mockReset();
  updateEntity.mockClear();
});

describe('the Assign action', () => {
  it('picks from the company’s members with the right to assign, not the user directory', async () => {
    const entity = assign?.input?.refEntity ?? '';
    expect(entity).not.toBe('User');
    const source = refSource(entity);
    expect(source).toBeDefined();
    callErpFunction.mockResolvedValueOnce({ items: [{ id: 'u2', name: 'Omar Said' }] });
    await expect(source?.search('om', 8)).resolves.toEqual([
      { id: 'u2', name: 'Omar Said', email: '' },
    ]);
    expect(callErpFunction).toHaveBeenCalledWith(
      'listAssignableMembers',
      { q: 'om', limit: 8 },
      undefined,
    );
  });

  it('saves the assignee the lookup confirms; the server names them', async () => {
    callErpFunction.mockResolvedValueOnce({ items: [{ id: 'u2', name: 'Omar Said' }] });
    await assign?.run({ id: 't1', status: 'todo' }, { value: 'u2' });
    expect(callErpFunction).toHaveBeenCalledWith(
      'listAssignableMembers',
      { ids: ['u2'] },
      undefined,
    );
    expect(updateEntity).toHaveBeenCalledWith('Task', 't1', { assigned_to: 'u2' });
  });

  it('says to choose someone else when the person has left the company', async () => {
    callErpFunction.mockResolvedValueOnce({ items: [] });
    await expect(assign?.run({ id: 't1', status: 'todo' }, { value: 'gone' })).rejects.toThrow(
      'That person is no longer a member of this company. Choose someone else.',
    );
    expect(updateEntity).not.toHaveBeenCalled();
  });
});
