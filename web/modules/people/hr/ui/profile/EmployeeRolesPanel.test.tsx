/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  may: new Set<string>(),
  asked: [] as (string | null)[],
  roles: [] as unknown[],
}));

vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => (permission: string) => mocks.may.has(permission),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    mocks.asked.push(key);
    return { data: key ? mocks.roles : undefined, loading: false, error: null, reload: vi.fn() };
  },
}));

import { EmployeeRolesPanel } from './EmployeeRolesPanel';

const show = (userId = 'u-1') =>
  render(
    <MemoryRouter>
      <EmployeeRolesPanel userId={userId} name="Nadia" />
    </MemoryRouter>,
  );

beforeEach(() => {
  mocks.may = new Set(['user_roles:view', 'access_control:manage']);
  mocks.asked = [];
  mocks.roles = [
    { type: 'cashier' },
    { type: 'accountant', branches: 2 },
    { type: 'cashier', name: 'Night till' },
  ];
});
afterEach(cleanup);

describe('the roles on an employee profile', () => {
  it('lists every job and leads to where they are changed', () => {
    show();
    const list = screen.getByRole('list', { name: 'Roles' });
    expect([...list.children].map((li) => li.textContent)).toEqual([
      'Cashier',
      'Accountant, 2 branches',
      'Night till',
    ]);
    expect(screen.getByRole('link', { name: 'Add or change roles' }).getAttribute('href')).toBe(
      '/erp/access/person/u-1',
    );
  });

  it('offers no change to a viewer who may only look', () => {
    mocks.may = new Set(['user_roles:view']);
    show();
    expect(screen.getByText('Cashier')).toBeTruthy();
    expect(screen.queryByRole('link')).toBeNull();
  });

  it('asks for nothing and shows nothing without the permission', () => {
    mocks.may = new Set();
    const { container } = show();
    expect(container.textContent).toBe('');
    expect(mocks.asked).toEqual([null]);
  });

  it('says when the employee has no login', () => {
    show('');
    expect(screen.getByText(/No login yet/)).toBeTruthy();
    expect(screen.queryByRole('link')).toBeNull();
  });
});
