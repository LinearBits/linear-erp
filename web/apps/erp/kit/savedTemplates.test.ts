import { describe, expect, it } from 'vitest';
import type { ErpEntityField, ErpEntitySurface } from './entity';
import { keepableValues, templateKeepables } from './recordTemplates';
import {
  isFromElsewhere,
  readSavedValues,
  savedValues,
  scrubPrivateValues,
  TEMPLATE_COMPANY,
  templateUse,
} from './savedTemplates';

const field = (
  key: string,
  label: string,
  type: ErpEntityField['type'] = 'text',
): ErpEntityField => ({ key, label, type });

const EMPLOYEE: ErpEntitySurface = {
  id: 'employees',
  entity: 'Employee',
  title: 'Employees',
  noun: 'Employee',
  resource: 'employees',
  titleField: 'full_name',
  fields: [
    field('full_name', 'Name'),
    { ...field('department_id', 'Department', 'ref'), refEntity: 'Department' },
    field('job_title', 'Job title'),
    field('salary', 'Salary', 'money'),
    field('overtime_pay', 'Overtime', 'enum'),
    field('tax_id', 'Tax number'),
    field('address', 'Address', 'longtext'),
    field('nationality', 'Nationality'),
  ],
};
const PERSON = {
  full_name: 'Sara Kim',
  department_id: 'dep-1',
  job_title: 'Cashier',
  salary: 12000,
  overtime_pay: 'time_and_half',
  tax_id: '555-1',
  address: '9 Nile St',
  nationality: 'Egyptian',
};

describe('what a template may hold', () => {
  const use = (item: ErpEntityField, entity = 'Customer') => templateUse({ entity }, item);

  it.each([
    field('tax_id', 'Tax ID'),
    field('swift', 'SWIFT code'),
    field('iban', 'IBAN'),
    field('bank_name', 'Bank'),
    field('hourly_rate', 'Hourly rate', 'money'),
    field('consent_marketing', 'Agreed to offers and news', 'boolean'),
    field('date_of_birth', 'Date of birth', 'date'),
    field('pos_pin', 'Till code'),
    field('custom_fields.nid', 'National ID'),
    field('custom_fields.x1', 'الرقم القومي'),
    field('custom_fields.basic', 'Basic pay', 'number'),
  ])('never $label', (item) => {
    expect(use(item)).toBe('never');
  });

  it('never an amount of a record about one person’s pay, though the same word is plain elsewhere', () => {
    const amount = field('amount', 'Amount', 'money');
    expect(use(amount, 'PayrollPayItem')).toBe('never');
    expect(use(amount, 'SalaryComponent')).toBe('keep');
    expect(use(amount, 'Expense')).toBe('keep');
  });

  it.each([
    field('address', 'Address', 'longtext'),
    field('shipping_city', 'City'),
    field('nationality', 'Nationality'),
    field('emergency_contact_name', 'Emergency contact'),
    field('custom_fields.mail', 'Second e-mail'),
    field('salary_min', 'Salary from', 'money'),
  ])('$label only when it is ticked', (item) => {
    expect(use(item)).toBe('offer');
  });

  it.each([
    field('tax_rate', 'Tax rate', 'percent'),
    field('employment_type', 'Employment type', 'enum'),
    field('payment_terms', 'Payment terms'),
    field('email_subject', 'Email subject'),
    field('is_pinned', 'Pin to the top', 'boolean'),
    field('auto_email', 'Email it to the customer', 'boolean'),
    field('birthday_times', 'Points on a birthday, times', 'percent'),
    field('name', 'Name on the card'),
    { ...field('payment_account_id', 'Bank account', 'ref'), refEntity: 'Account' },
  ])('$label like any other', (item) => {
    expect(use(item)).toBe('keep');
  });

  it('offers a person’s record without pay and government numbers, their details unticked', () => {
    const offered = keepableValues(EMPLOYEE, PERSON);
    expect(offered.map((item) => [item.key, item.keep])).toEqual([
      ['full_name', false],
      ['department_id', true],
      ['job_title', true],
      ['address', false],
      ['nationality', false],
    ]);
  });

  it('drops them from a template saved before the rule, on every way out', () => {
    const { values, leftOut } = readSavedValues(EMPLOYEE, PERSON, 'co-1');
    expect(Object.keys(values)).toEqual([
      'full_name',
      'department_id',
      'job_title',
      'address',
      'nationality',
    ]);
    expect(leftOut).toEqual([]);
    expect(savedValues(EMPLOYEE, { job_title: 'Cashier', salary: 1 }, undefined)).toEqual({
      job_title: 'Cashier',
    });
    expect(templateKeepables(EMPLOYEE, { salary: 1, job_title: 'Cashier' })).toHaveLength(1);
  });
});

describe('a template and its company', () => {
  const surface: ErpEntitySurface = {
    id: 'orders',
    entity: 'Order',
    title: 'Orders',
    noun: 'Order',
    resource: 'orders',
    fields: [
      field('note', 'Note'),
      { ...field('warehouse_id', 'Warehouse', 'ref'), refEntity: 'Warehouse' },
      {
        ...field('unit', 'Unit', 'ref'),
        refEntity: 'UnitOfMeasure',
        refValueField: 'abbreviation',
      },
      {
        ...field('lines', 'Lines', 'json'),
        rows: {
          noun: 'line',
          fields: [
            { ...field('product_id', 'Product', 'ref'), refEntity: 'Product' },
            field('quantity', 'Quantity', 'number'),
          ],
        },
      },
      {
        ...field('stages', 'Stages', 'json'),
        rows: {
          noun: 'stage',
          fields: [{ ...field('person', 'Person', 'ref'), refEntity: 'User' }],
          toRow: (item) => ({ person: (item as { users: string[] }).users[0] }),
        },
      },
    ],
  };
  const values = {
    note: 'Leave at the door',
    warehouse_id: 'wh-1',
    unit: 'kg',
    lines: [
      { product_id: 'p-1', quantity: 2 },
      { product_id: 'p-2', quantity: 5 },
    ],
    stages: [{ users: ['u-1'], needs: 1 }],
  };
  const stored = savedValues(surface, values, 'co-1');

  it('gives back everything in the company it was saved in', () => {
    expect(stored[TEMPLATE_COMPANY]).toBe('co-1');
    expect([
      isFromElsewhere(stored, 'co-1'),
      isFromElsewhere(stored, 'co-2'),
      isFromElsewhere(stored, undefined),
      isFromElsewhere({ note: 'Hi' }, 'co-2'),
    ]).toEqual([false, true, true, false]);
    expect(readSavedValues(surface, stored, 'co-1')).toEqual({ values, leftOut: [] });
  });

  it('leaves out other companies’ records, also inside rows, and keeps plain values', () => {
    const read = readSavedValues(surface, stored, 'co-2');
    expect(read.values).toEqual({
      note: 'Leave at the door',
      unit: 'kg',
      lines: [{ quantity: 2 }, { quantity: 5 }],
      stages: [{ users: [], needs: 1 }],
    });
    expect(read.leftOut.map((item) => item.label)).toEqual(['Warehouse', 'Lines', 'Stages']);
  });

  it('keeps those records when the template is changed from another company', () => {
    const { values: here } = readSavedValues(surface, stored, 'co-2');
    const { stages: _dropped, ...rest } = here;
    const changed = savedValues(surface, { ...rest, note: 'Ring first' }, 'co-2', stored);
    expect(readSavedValues(surface, changed, 'co-1').values).toEqual({
      note: 'Ring first',
      warehouse_id: 'wh-1',
      unit: 'kg',
      lines: values.lines,
    });
  });

  it('moves a template with no records in it to the company it is changed in', () => {
    const plain = savedValues(surface, { note: 'Hi' }, 'co-1');
    const changed = savedValues(surface, { note: 'Hello' }, 'co-2', plain);
    expect(changed).toEqual(savedValues(surface, { note: 'Hello' }, 'co-2'));
  });

  it('scrubs private fields stored before the rule while preserving allowed fields and company scope', () => {
    const legacy = {
      [TEMPLATE_COMPANY]: 'co-1',
      job_title: 'Cashier',
      national_id: '12345678901234',
      salary: 9000,
    };
    expect(scrubPrivateValues(EMPLOYEE, legacy)).toEqual({
      [TEMPLATE_COMPANY]: 'co-1',
      job_title: 'Cashier',
    });
    expect(
      scrubPrivateValues(EMPLOYEE, { [TEMPLATE_COMPANY]: 'co-1', job_title: 'Cashier' }),
    ).toBeNull();
  });
});
