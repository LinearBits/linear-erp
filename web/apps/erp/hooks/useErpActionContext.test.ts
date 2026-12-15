import { describe, expect, it } from 'vitest';
import { readViewer } from './useErpActionContext';

describe('readViewer', () => {
  it('reads the account, its session employee, the company employee, and the roles', () => {
    expect(
      readViewer(
        { id: 'u1', employee_id: 'e1', role_type: 'Manager', base_role_type: 'manager' },
        { employee: { id: 'e2' } },
      ),
    ).toEqual({ userId: 'u1', employeeIds: ['e1', 'e2'], roles: ['manager'] });
  });

  it('keeps one id per employee and nothing it could not read', () => {
    expect(readViewer({ id: 'u1', employee_id: 'e1' }, { employee: { id: 'e1' } })).toEqual({
      userId: 'u1',
      employeeIds: ['e1'],
      roles: [],
    });
    expect(readViewer(null, null)).toEqual({ employeeIds: [], roles: [] });
  });
});
