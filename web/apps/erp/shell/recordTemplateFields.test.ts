import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { formFields } from '@erp/kit/entity';
import { templateUse } from '@erp/kit/savedTemplates';
import { ERP_ALL_MODULES } from './moduleRegistry';

const SURFACES = ERP_ALL_MODULES.flatMap((module) => module.entities ?? []).filter(
  (surface) => surface.allowCreate,
);

/** The Go list `name = []string{…}`, as the server keeps it. */
function serverList(file: string, name: string): readonly string[] {
  const source = readFileSync(
    new URL(`../../../../backend/internal/platform/entitypolicy/${file}`, import.meta.url),
    'utf8',
  );
  const list = new RegExp(`${name} = \\[\\]string\\{([^}]*)\\}`).exec(source)?.[1] ?? '';
  return [...list.matchAll(/"([a-z_]+)"/g)].map((match) => match[1]!);
}

describe('private fields of every create form', () => {
  it('stay out of templates, and nothing else does', () => {
    const never: Record<string, readonly string[]> = {};
    for (const surface of SURFACES) {
      const keys = formFields(surface)
        .filter((field) => templateUse(surface, field) === 'never')
        .map((field) => field.key);
      if (keys.length > 0) never[surface.entity] = keys.sort();
    }
    expect(never).toEqual({
      BenefitEnrollment: ['employee_cost', 'employer_cost'],
      CommissionEntry: ['commission_amount'],
      Company: ['tax_id'],
      Customer: ['consent_marketing', 'tax_id'],
      Employee: [
        'bank_account_number',
        'bank_name',
        'date_of_birth',
        'hourly_rate',
        'overtime_pay',
        'salary',
        'salary_type',
        'social_security_number',
        'tax_id',
      ],
      EmployeeDocument: ['id_number'],
      EmployeeLoan: ['installment_amount', 'principal'],
      EmployeeSalaryComponent: ['amount', 'rate'],
      PayrollPayItem: ['amount'],
      Vendor: ['bank_account_number', 'bank_name', 'iban', 'swift', 'tax_id'],
    });
  });

  it.each([
    ['Employee', 'employee_compensation.go', 'EmployeeCompensationFields'],
    ['Vendor', 'vendor_bank.go', 'VendorBankFields'],
  ])('cover what the server shows only to some roles on %s', (entity, file, name) => {
    const guarded = serverList(file, name);
    expect(guarded.length).toBeGreaterThan(3);
    for (const surface of SURFACES.filter((item) => item.entity === entity)) {
      const fields = formFields(surface).filter((field) => guarded.includes(field.key));
      expect(fields.length).toBeGreaterThan(3);
      expect(fields.filter((field) => templateUse(surface, field) !== 'never')).toEqual([]);
    }
  });
});
