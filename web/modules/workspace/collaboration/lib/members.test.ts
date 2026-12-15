import { afterEach, describe, expect, it, vi } from 'vitest';

const callErpFunction = vi.fn(async (..._args: unknown[]): Promise<unknown> => ({ items: [] }));
vi.mock('@erp-platform/api/client', () => ({
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
}));

import { membersById, readMembers, searchMembers } from './members';

afterEach(() => callErpFunction.mockClear());

describe('readMembers', () => {
  it('keeps each member with an id and a name once', () => {
    expect(
      readMembers({
        items: [
          { id: ' u2 ', name: 'Omar  Said', email: 'omar@example.com' },
          { id: 'u3', name: 'Nadia' },
          { id: 'u2', name: 'Omar again' },
          { id: 'u4', name: '' },
          { name: 'No id' },
          'junk',
        ],
      }),
    ).toEqual([
      { id: 'u2', name: 'Omar Said', email: 'omar@example.com' },
      { id: 'u3', name: 'Nadia', email: '' },
    ]);
    expect(readMembers(null)).toEqual([]);
    expect(readMembers({ items: 'nope' })).toEqual([]);
  });
});

describe('member lookups', () => {
  it('searches by name through the lookup it is given', async () => {
    callErpFunction.mockResolvedValueOnce({ items: [{ id: 'u2', name: 'Omar Said' }] });
    await expect(searchMembers('listMentionableMembers', 'om', 9)).resolves.toEqual([
      { id: 'u2', name: 'Omar Said', email: '' },
    ]);
    expect(callErpFunction).toHaveBeenCalledWith(
      'listMentionableMembers',
      { q: 'om', limit: 9 },
      undefined,
    );
  });

  it('reads members by id, and asks nothing for no ids', async () => {
    callErpFunction.mockResolvedValueOnce({ items: [{ id: 'u2', name: 'Omar Said' }] });
    await expect(membersById('listAssignableMembers', [' u2 ', 'u2', ''])).resolves.toEqual([
      { id: 'u2', name: 'Omar Said', email: '' },
    ]);
    expect(callErpFunction).toHaveBeenCalledWith(
      'listAssignableMembers',
      { ids: ['u2'] },
      undefined,
    );
    callErpFunction.mockClear();
    await expect(membersById('listAssignableMembers', [' '])).resolves.toEqual([]);
    expect(callErpFunction).not.toHaveBeenCalled();
  });
});
