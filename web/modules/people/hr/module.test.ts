import { describe, expect, it } from 'vitest';
import hr from './module';

describe('hr module', () => {
  it('lists its entity screens in the same order', () => {
    expect(hr.entities?.map((surface) => surface.id)).toEqual([
      'employees',
      'departments',
      'documents',
      'contracts',
      'leave-requests',
      'leave-balances',
      'leave-adjustments',
      'time-logs',
      'leave-types',
      'attendance',
      'holidays',
    ]);
  });

  it('starts a new employee with no pay values, which need compensation rights to set', () => {
    const employees = hr.entities?.find((surface) => surface.id === 'employees');
    const pay = ['salary', 'salary_type', 'hourly_rate', 'bank_name', 'bank_account_number'];
    const defaults = (employees?.fields ?? [])
      .filter((field) => pay.includes(field.key))
      .map((field) => [field.key, field.defaultValue]);
    expect(defaults).toHaveLength(pay.length);
    expect(defaults.filter(([, value]) => value !== undefined)).toEqual([]);
  });

  it('opens an employee on the profile page', () => {
    const employees = hr.entities?.find((surface) => surface.id === 'employees');
    expect(employees?.recordPage).toBe('profile');
    expect(hr.pages?.some((page) => page.path === 'profile')).toBe(true);
  });
});
