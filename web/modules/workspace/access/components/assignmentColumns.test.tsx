/**
 * @vitest-environment happy-dom
 */
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import type { AssignmentRow } from '../lib/assignments';
import { assignmentColumns } from './assignmentColumns';

const row = (patch: Partial<AssignmentRow>): AssignmentRow => ({
  key: 'a-1',
  ids: ['a-1'],
  userId: 'u-1',
  name: 'Grace',
  email: 'grace@acme.io',
  roleType: 'manager',
  roleId: '',
  roleName: '',
  companyId: '',
  companyName: '',
  status: 'active',
  isActive: true,
  effective: true,
  validFrom: '',
  expiresAt: '',
  note: '',
  warehouseIds: [],
  ...patch,
});

afterEach(cleanup);

function cell(key: string, value: AssignmentRow) {
  const column = assignmentColumns(new Date('2026-06-01T00:00:00Z')).find((c) => c.key === key);
  if (!column) throw new Error(`no ${key} column`);
  return render(<>{column.render(value)}</>);
}

describe('assignment columns', () => {
  it('shows the role, company, state and end day every assignment table shares', () => {
    expect(assignmentColumns(new Date()).map((c) => c.header)).toEqual([
      'Role',
      'Company',
      'State',
      'Ends',
    ]);
  });

  it('marks a custom role and names a company-wide grant', () => {
    cell('role', row({ roleId: 'r-9', roleName: 'Night shift' }));
    expect(screen.getByText('Custom')).toBeTruthy();
    cleanup();
    cell('company', row({}));
    expect(screen.getByText('Every company')).toBeTruthy();
  });

  it('says how many branches a role is limited to', () => {
    cell('role', row({ warehouseIds: ['w-1', 'w-2'] }));
    expect(screen.getByText('2 branches')).toBeTruthy();
    cleanup();
    cell('role', row({}));
    expect(screen.queryByText(/branch/)).toBeNull();
  });

  it('never calls a one-company grant company-wide when its name is withheld', () => {
    cell('company', row({ companyId: 'c-archived' }));
    expect(screen.queryByText('Every company')).toBeNull();
    expect(screen.getByText('One company')).toBeTruthy();
  });

  it('bolds the role only when it leads the row', () => {
    const lead = assignmentColumns(new Date(), { leading: true })[0];
    const plain = assignmentColumns(new Date())[0];
    if (!lead || !plain) throw new Error('no role column');
    const { container } = render(<>{lead.render(row({}))}</>);
    expect(container.querySelector('.font-medium')).not.toBeNull();
    cleanup();
    const other = render(<>{plain.render(row({}))}</>);
    expect(other.container.querySelector('.font-medium')).toBeNull();
  });
});
