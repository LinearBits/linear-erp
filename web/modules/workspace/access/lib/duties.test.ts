import { describe, expect, it } from 'vitest';
import {
  filterPeople,
  heldRoleReach,
  isQuiet,
  pairLabel,
  reviewCsvRows,
  type PersonAccess,
} from './duties';

const pair = {
  first: 'payment:create',
  second: 'vendor:create',
  reason: 'Could pay a supplier that does not exist.',
  mode: 'warn',
  starting: true,
} as const;

const person = (patch: Partial<PersonAccess>): PersonAccess => ({
  user_id: 'u-1',
  name: 'Mona Said',
  email: 'mona@shop.example',
  can_sign_in: true,
  last_sign_in: '2026-12-01T09:00:00Z',
  roles: [{ role_type: 'cashier', every_company: false, branches: ['Giza'] }],
  administrator: false,
  pairs: [],
  ...patch,
});
const now = new Date('2026-12-22T12:00:00Z');

describe('what one person should not do alone', () => {
  it('reads as a sentence', () => {
    expect(pairLabel(pair)).toBe('Create payments and create suppliers');
    expect(pairLabel({ first: 'employeecompensation:edit', second: 'payrollrun:create' })).toMatch(
      /^Edit pay and create /,
    );
  });

  it('counts an account as quiet when it may sign in and has not for long', () => {
    expect(isQuiet(person({}), now)).toBe(false);
    expect(isQuiet(person({ last_sign_in: '2026-08-01T09:00:00Z' }), now)).toBe(true);
    const { last_sign_in: _, ...never } = person({});
    expect(isQuiet(never, now)).toBe(true);
    expect(isQuiet({ ...never, can_sign_in: false }, now)).toBe(false);
  });

  it('finds people by name, role and branch', () => {
    const people = [
      person({}),
      person({ user_id: 'u-2', name: 'Omar', email: '', pairs: [pair] }),
      person({
        user_id: 'u-3',
        name: 'Lena',
        administrator: true,
        roles: [{ role_type: 'company_admin', every_company: true, branches: [] }],
      }),
    ];
    const ids = (...args: Parameters<typeof filterPeople>) =>
      filterPeople(...args).map((p) => p.user_id);
    expect(ids(people, 'pairs', '', now)).toEqual(['u-2']);
    expect(ids(people, 'admins', '', now)).toEqual(['u-3']);
    expect(ids(people, 'all', 'giza', now)).toEqual(['u-1', 'u-2']);
    expect(ids(people, 'all', 'omar', now)).toEqual(['u-2']);
  });

  it('exports one line per role', () => {
    const rows = reviewCsvRows([
      person({
        pairs: [pair],
        roles: [
          { role_type: 'cashier', every_company: false, branches: ['Giza', 'Maadi'] },
          { role_type: 'employee', role_name: 'Buyer', every_company: false, branches: [] },
        ],
      }),
      person({ user_id: 'u-3', administrator: true }),
    ]);
    expect(rows).toHaveLength(3);
    expect(rows[0]?.slice(4)).toEqual([
      'Cashier',
      'Giza, Maadi',
      '',
      'Create payments and create suppliers',
    ]);
    expect(rows[1]?.slice(4, 6)).toEqual(['Buyer', 'Every branch']);
    expect(rows[2]?.[7]).toBe('Everything (administrator)');
    expect(heldRoleReach({ role_type: 'x', every_company: true, branches: [] })).toBe(
      'Every company',
    );
  });
});
