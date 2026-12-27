import { describe, expect, it } from 'vitest';
import {
  coerceFormValue,
  defineEntitySurface,
  entityNoun,
  formatFieldValue,
  formFields,
  FieldValueError,
  inputValueOf,
  labelFields,
  pickRecordLabel,
  startCase,
  tableFields,
  type ErpEntityField,
} from './entity';
import { defineModule, canAccessPermission } from '@linearbits/sdk';
import { CoinsIcon } from 'lucide-react';

const status: ErpEntityField = {
  key: 'status',
  label: 'Status',
  type: 'enum',
  options: [
    { value: 'paid', label: 'Paid', tone: 'good' },
    { value: 'unpaid', label: 'Unpaid', tone: 'warn' },
  ],
};

describe('entity surfaces', () => {
  it('rejects enums without options and repeated keys', () => {
    expect(() =>
      defineEntitySurface({
        id: 'x',
        entity: 'X',
        title: 'X',
        noun: 'X',
        resource: 'x',
        fields: [{ key: 'kind', label: 'Kind', type: 'enum' }],
      }),
    ).toThrow(/needs options/);
    expect(() =>
      defineEntitySurface({
        id: 'x',
        entity: 'X',
        title: 'X',
        noun: 'X',
        resource: 'x',
        fields: [status, status],
      }),
    ).toThrow(/repeats "status"/);
  });

  it('uses explicit columns, otherwise the first six non-long fields', () => {
    const fields: ErpEntityField[] = Array.from({ length: 8 }, (_, i) => ({
      key: `f${i}`,
      label: `F${i}`,
      type: 'text',
    }));
    const implicit = defineEntitySurface({
      id: 'a',
      entity: 'A',
      title: 'A',
      noun: 'A',
      resource: 'a',
      fields,
    });
    expect(tableFields(implicit).map((f) => f.key)).toEqual(['f0', 'f1', 'f2', 'f3', 'f4', 'f5']);
    const explicit = defineEntitySurface({
      id: 'b',
      entity: 'B',
      title: 'B',
      noun: 'B',
      resource: 'b',
      fields: [
        { key: 'a', label: 'A', type: 'text', column: true },
        { key: 'b', label: 'B', type: 'text', readOnly: true },
      ],
    });
    expect(tableFields(explicit).map((f) => f.key)).toEqual(['a']);
    expect(formFields(explicit).map((f) => f.key)).toEqual(['a']);
  });
});

describe('formatting', () => {
  it('labels enums, prices money with the record or fallback currency, and names refs', () => {
    expect(formatFieldValue(status, { status: 'paid' })).toBe('Paid');
    expect(formatFieldValue(status, { status: 'on_hold' })).toBe('On hold');
    const money: ErpEntityField = { key: 'amount', label: 'Amount', type: 'money' };
    expect(formatFieldValue(money, { amount: 12.5, currency: 'EUR' })).toMatch(/12[.,]50/);
    expect(formatFieldValue(money, { amount: 3 }, { fallbackCurrency: 'USD' })).toMatch(/\$|USD/);
    expect(formatFieldValue(money, { amount: 3 })).toBe('3');
    expect(formatFieldValue(money, { amount: 12.5, currency: ' usd ' })).toBe(
      formatFieldValue(money, { amount: 12.5, currency: 'USD' }),
    );
    const ref: ErpEntityField = {
      key: 'employee_id',
      label: 'Employee',
      type: 'ref',
      refEntity: 'Employee',
    };
    expect(
      formatFieldValue(
        ref,
        { employee_id: 'e1' },
        { refLabels: new Map([['e1', 'Amira Hassan']]) },
      ),
    ).toBe('Amira Hassan');
    expect(formatFieldValue(ref, { employee_id: 'e2' })).toBe('e2');
    expect(formatFieldValue(status, { status: null })).toBe('');
  });

  it('picks the human label of a referenced record', () => {
    expect(pickRecordLabel({ id: 'x', full_name: 'Amira Hassan', email: 'a@x.io' })).toBe(
      'Amira Hassan',
    );
    expect(pickRecordLabel({ id: 'x', first_name: 'Omar', last_name: 'Said' })).toBe('Omar Said');
    expect(pickRecordLabel({ id: 'abcdef1234', invoice_number: 'INV-7' })).toBe('INV-7');
    expect(pickRecordLabel({ id: 'abcdef1234' })).toBe('abcdef12');
  });

  it('reads enough of a referenced record to label it as the whole record would', () => {
    // Every text column these entities could be labelled by, as the server lists them.
    const columns: Readonly<Record<string, readonly string[]>> = {
      Account: ['account_code', 'account_name', 'account_type'],
      Category: ['code', 'description', 'name'],
      Department: ['code', 'description', 'name'],
      Product: ['barcode', 'model_number', 'name', 'scale_number', 'sku'],
      ProductVariant: ['barcode', 'name', 'scale_number', 'sku'],
      Register: ['code', 'location', 'name', 'register_number'],
      Sale: ['cashier_name', 'customer_name', 'invoice_number', 'sale_number', 'status'],
      Vendor: ['contact_name', 'email', 'name', 'phone'],
      Warehouse: ['address', 'code', 'email', 'name'],
    };
    for (const [entity, all] of Object.entries(columns)) {
      const fields = labelFields(entity) ?? [];
      const blank = new Set<string>();
      for (let round = 0; round <= fields.length; round += 1) {
        const whole = {
          id: 'abcdef1234',
          ...Object.fromEntries(all.map((key) => [key, blank.has(key) ? '' : key])),
        };
        const read = Object.fromEntries(
          Object.entries(whole).filter(([key]) => key === 'id' || fields.includes(key)),
        );
        const label = pickRecordLabel(read);
        expect([entity, label]).toEqual([entity, pickRecordLabel(whole)]);
        blank.add(label);
      }
    }
    expect(labelFields('RFQ')).toBeUndefined();
  });

  it('round-trips form values by type', () => {
    expect(coerceFormValue({ key: 'n', label: 'N', type: 'money' }, '12.5')).toBe(12.5);
    expect(coerceFormValue({ key: 'n', label: 'N', type: 'integer' }, '7')).toBe(7);
    expect(coerceFormValue({ key: 'n', label: 'N', type: 'integer' }, '1e3')).toBe(1000);
    expect(coerceFormValue({ key: 'n', label: 'N', type: 'integer' }, '2.7')).toBe('2.7');
    expect(coerceFormValue({ key: 'n', label: 'N', type: 'text' }, '  ')).toBeNull();
    expect(coerceFormValue({ key: 'b', label: 'B', type: 'boolean' }, true)).toBe(true);
    expect(coerceFormValue({ key: 'j', label: 'J', type: 'json' }, '{"a":1}')).toEqual({ a: 1 });
    expect(inputValueOf({ key: 'd', label: 'D', type: 'date' }, '2026-11-28T10:00:00Z')).toBe(
      '2026-11-28',
    );
    const currency = { key: 'c', label: 'C', type: 'text', defaultValue: 'USD' } as const;
    expect(inputValueOf(currency, undefined, true)).toBe('USD');
    // An existing record's empty field stays empty: saving must not invent a value.
    expect(inputValueOf(currency, null)).toBe('');
    expect(() => coerceFormValue({ key: 'j', label: 'Rules', type: 'json' }, '{oops')).toThrow(
      FieldValueError,
    );
  });

  it('shows calendar dates as the same day in every time zone', () => {
    const day: ErpEntityField = { key: 'd', label: 'D', type: 'date' };
    expect(formatFieldValue(day, { d: '2026-03-05' })).toMatch(/5/);
    expect(formatFieldValue(day, { d: '2026-03-05' })).not.toMatch(/\b4\b/);
  });
});

describe('modules', () => {
  it('rejects empty modules, bad ids, and repeated paths', () => {
    expect(() =>
      defineModule({
        id: 'Bad',
        suite: 'commerce',
        title: 'B',
        description: '',
        icon: CoinsIcon,
        category: 'Sales',
        pages: [],
      }),
    ).toThrow(/kebab-case/);
    expect(() =>
      defineModule({
        id: 'empty',
        suite: 'commerce',
        title: 'E',
        description: '',
        icon: CoinsIcon,
        category: 'Sales',
      }),
    ).toThrow(/no pages, entities, or platform contributions/);
    const load = () => Promise.resolve({ default: () => null });
    expect(() =>
      defineModule({
        id: 'dup',
        suite: 'commerce',
        title: 'D',
        description: '',
        icon: CoinsIcon,
        category: 'Sales',
        pages: [
          { path: 'a', title: 'A', load },
          { path: 'a', title: 'A2', load },
        ],
      }),
    ).toThrow(/repeats path "a"/);
  });
});

describe('permissions', () => {
  it('follows the ERP server rule: explicit false denies, admin and * grant, * row is the fallback', () => {
    const perms = {
      '*': { view: true, create: true },
      tip_entries: { view: true, delete: false, admin: false },
      payroll: { admin: true },
    };
    expect(canAccessPermission(perms, 'tip_entries:view')).toBe(true);
    expect(canAccessPermission(perms, 'tip_entries:delete')).toBe(false);
    expect(canAccessPermission(perms, 'tip_entries:create')).toBe(false);
    expect(canAccessPermission(perms, 'payroll:approve')).toBe(true);
    expect(canAccessPermission(perms, 'customers:create')).toBe(true);
    expect(canAccessPermission(perms, 'customers:delete')).toBe(false);
    expect(canAccessPermission(perms, 'Customers')).toBe(true);
    expect(canAccessPermission(null, 'customers:view')).toBe(false);
    expect(canAccessPermission(null, undefined)).toBe(true);
  });
});

describe('the names of records', () => {
  it('are the words of their screens', () => {
    const said = (entity: string) => startCase(entityNoun(entity));
    expect(['SalesOrder', 'SalesDelivery', 'ApprovalWorkflow'].map(said)).toEqual([
      'Sales order',
      'Delivery',
      'Approval request',
    ]);
    expect(['RFQ', 'EInvoice', 'POSKitchenTicket', 'VendorContract'].map(said)).toEqual([
      'RFQ',
      'E-invoice',
      'Kitchen ticket',
      'Supplier contract',
    ]);
  });
});
