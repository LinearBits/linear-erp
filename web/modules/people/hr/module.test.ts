import { describe, expect, it } from 'vitest';
import hr from './module';

/** What only someone who may edit pay sets: EmployeeCompensationFields on the server. */
const PAY_FIELDS: readonly string[] = [
  'salary',
  'salary_type',
  'hourly_rate',
  'overtime_pay',
  'bank_account_number',
  'bank_name',
  'social_security_number',
  'tax_id',
];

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
    const defaults = (employees?.fields ?? [])
      .filter((field) => PAY_FIELDS.includes(field.key))
      .map((field) => [field.key, field.defaultValue]);
    expect(defaults.map(([key]) => key)).toEqual(
      expect.arrayContaining([
        'salary',
        'salary_type',
        'hourly_rate',
        'bank_name',
        'bank_account_number',
      ]),
    );
    expect(defaults.filter(([, value]) => value !== undefined)).toEqual([]);
  });

  it('sets no pay value from a template either: the server would refuse the new employee', async () => {
    const employees = hr.entities?.find((surface) => surface.id === 'employees');
    const presets = [...(employees?.presets ?? []), ...((await employees?.loadPresets?.()) ?? [])];
    expect(presets.length).toBeGreaterThan(0);
    const paid = presets.flatMap((preset) =>
      Object.keys(preset.values)
        .filter((key) => PAY_FIELDS.includes(key))
        .map((key) => `${preset.id}: ${key}`),
    );
    expect(paid).toEqual([]);
  });

  it('opens an employee on the profile page', () => {
    const employees = hr.entities?.find((surface) => surface.id === 'employees');
    expect(employees?.recordPage).toBe('profile');
    expect(hr.pages?.some((page) => page.path === 'profile')).toBe(true);
  });
});
