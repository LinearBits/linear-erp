import { existsSync, readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import {
  hasOwnPayload,
  OWN_PAYLOADS,
  recordTypeOfEvent,
  recordTypeOfStart,
  startFields,
  tellsMoreThanRecord,
} from './eventPayloads';
import type { RecordField } from './recordFields';

const onServer = (path: string) =>
  fileURLToPath(new URL(`../../../../../backend/internal/${path}`, import.meta.url));

const SAMPLES = onServer('modules/workflow/testdata/trigger-samples.json');
const COMPENSATION = onServer('platform/entitypolicy/employee_compensation.go');
const ACCOUNT_CHANGES = onServer('modules/auth/users/announce.go');

/** Where the server sends what the samples leave out: a fact only some of these events tell. */
const SENT_BY: Readonly<Record<string, string>> = {
  'pos.cash.adjusted': 'modules/pos/types/entities.go',
  'pos.session.variance_exceeded': 'modules/pos/service/session_close_effects.go',
  'product.price_changed': 'modules/catalog/service/price_history.go',
  'sale.created': 'modules/sales/service/service_sale_core.go',
  'sale.voided': 'modules/sales/service/service_impl_void.go',
  'stock.low': 'modules/inventory/service/stock_low_events.go',
  'stock.updated': 'modules/inventory/service/service_stock_core_atomic.go',
};

/** Changes of a record that are told in a message of their own, not with every field of the record. */
const CHANGE_IN_OWN_WORDS: ReadonlySet<string> = new Set([
  'gift_card.issued',
  'gift_card.redeemed',
  'pos.cash.adjusted',
  'pos.session.closed',
  'pos.session.opened',
  'return.completed',
  'sale.created',
  'sale.voided',
  'user.created',
  'user.status_changed',
]);

interface Sample {
  readonly trigger: { readonly payload?: Readonly<Record<string, unknown>> };
}

const field = (name: string): RecordField => ({ name, label: name, kind: 'text' });

const FIELDS: readonly RecordField[] = [
  { name: 'total', label: 'Order total', kind: 'number' },
  { name: 'note', label: 'Note', kind: 'text' },
  { name: 'status', label: 'Status', kind: 'text', options: ['draft', 'confirmed'] },
];

describe('recordTypeOfStart', () => {
  it('reads the record type of an event from its name', () => {
    expect(recordTypeOfEvent('sales_order.confirmed')).toBe('SalesOrder');
    expect(recordTypeOfEvent('order.created')).toBe('PurchaseOrder');
    expect(recordTypeOfEvent('pos.session.closed')).toBe('CashierSession');
    expect(recordTypeOfEvent('approval.requested')).toBe('');
    expect(recordTypeOfEvent('manual')).toBe('');
    expect(recordTypeOfEvent('')).toBe('');
  });

  it('takes the chosen record type for an event any record has', () => {
    expect(recordTypeOfStart({ event: 'entity.created', entityType: 'Supplier' })).toBe('Supplier');
    expect(recordTypeOfStart({ event: 'entity.created' })).toBe('');
    // A record type left over from another start does not count.
    expect(recordTypeOfStart({ event: 'stock.low', entityType: 'Supplier' })).toBe('Product');
    expect(recordTypeOfStart(undefined)).toBe('');
  });
});

describe('startFields', () => {
  it('offers every field of the record when the event carries the record', () => {
    expect(startFields({ event: 'entity.created' }, FIELDS)).toEqual(FIELDS);
    expect(startFields({ event: 'sales_order.confirmed' }, FIELDS)).toEqual(FIELDS);
  });

  it('adds the status before a move, with the same statuses to choose from', () => {
    const fields = startFields({ event: 'entity.status_changed' }, FIELDS);
    expect(fields.at(-1)).toEqual({
      name: 'old_status',
      label: 'Previous status',
      kind: 'text',
      options: ['draft', 'confirmed'],
    });
  });

  it('adds what an event tells besides the record it carries', () => {
    const added = (event: string) => startFields({ event }, FIELDS).slice(FIELDS.length);
    expect(startFields({ event: 'payroll_run.created' }, FIELDS)).toEqual(FIELDS);
    expect(added('stock_count.submitted').map((field) => [field.label, field.kind])).toEqual([
      ['Number of lines', 'number'],
      ['Lines with a difference', 'number'],
      ['Value of the difference', 'number'],
    ]);
    expect(added('payslip.finalized')).toEqual([
      { name: 'journal_entry_id', label: 'Journal entry', kind: 'record', record: 'JournalEntry' },
    ]);
    expect(added('purchase_order.received').at(-1)).toMatchObject({
      label: 'Previous status',
      options: ['draft', 'confirmed'],
    });
    // Nothing is offered as if it were everything while the record's own fields are not known.
    expect(startFields({ event: 'stock_count.submitted' }, [])).toEqual([]);
  });

  it('offers all of a record whose change is told with the record', () => {
    for (const event of ['expense.approved', 'fiscal_period.closed', 'journal.posted'])
      expect(startFields({ event }, FIELDS), event).toEqual(expect.arrayContaining([...FIELDS]));
    const names = startFields({ event: 'expense.recorded' }, FIELDS).map(({ name }) => name);
    expect(names.slice(FIELDS.length)).toEqual(['currency', 'payment_method', 'recorded_by']);
    expect(startFields({ event: 'journal.reversed' }, []).length).toBe(0);
  });

  it('leaves out what no workflow is told of a record', () => {
    const names = (event: string, given: readonly string[], entityType?: string) =>
      startFields({ event, entityType }, given.map(field)).map(({ name }) => name);
    expect(names('ticket.created', ['subject', 'client_ip', 'admin_note', 'raw_payload'])).toEqual([
      'subject',
    ]);
    expect(names('payment.failed', ['amount', 'bank_account', 'version'])).toEqual(['amount']);
    // A customer's tax number is told, an employee's is not.
    expect(names('customer.created', ['tax_id'])).toEqual(['tax_id']);
    expect(names('employee.hired', ['job_title', 'tax_id', 'salary'])).toEqual(['job_title']);
    expect(names('entity.updated', ['salary'], 'Employee')).toEqual([]);
    expect(names('entity.created', ['title', 'id_number'], 'EmployeeDocument')).toEqual(['title']);
    expect(names('entity.updated', ['total', 'request_hash'], 'Sale')).toEqual(['total']);
    // A run started by hand reads the stored record.
    expect(names('manual', ['version'])).toEqual(['version']);
  });

  it('takes a due date that is told as a moment for a moment', () => {
    const due = (event: string, own: readonly RecordField[] = []) =>
      startFields({ event }, own).find(({ name }) => name === 'due_date');
    for (const event of ['invoice.overdue', 'invoice.became_overdue', 'task.overdue'])
      expect(due(event), event).toEqual({ name: 'due_date', label: 'Due date', kind: 'datetime' });
    const day: RecordField = { name: 'due_date', label: 'Answers by', kind: 'date' };
    expect(due('rfq.sent', [day])).toEqual(day);
  });

  it('names what a comment is about apart from the comment itself', () => {
    const comment: readonly RecordField[] = [
      { name: 'content', label: 'Text', kind: 'text' },
      { name: 'entity_type', label: 'Entity type', kind: 'text' },
    ];
    const told = { name: 'about_type', label: 'About what kind of record', kind: 'text' };
    expect(startFields({ event: 'entity.created' }, comment)).toEqual([comment[0], told]);
    // A run started by hand reads the stored comment.
    expect(startFields({ event: 'manual' }, comment)).toEqual(comment);
  });

  it('leaves out what a till does not tell when it opens', () => {
    const session: readonly RecordField[] = [
      { name: 'opening_balance', label: 'Opening float', kind: 'number' },
      { name: 'closing_balance', label: 'Counted cash', kind: 'number' },
    ];
    const fields = startFields({ event: 'pos.session.opened' }, session);
    expect(fields).toEqual(
      expect.arrayContaining([
        { name: 'cashier_id', label: 'Cashier', kind: 'record', record: 'Employee' },
        session[0],
        { name: 'opened_at', label: 'Opened at', kind: 'datetime' },
      ]),
    );
    expect(fields).not.toContainEqual(session[1]);
  });

  it('offers the reason somebody gave and all an account tells of a person', () => {
    const labels = (event: string) => startFields({ event }, []).map((field) => field.label);
    expect(labels('approval.decided')).toContain('Reason');
    expect(labels('sale.voided')).toContain('Reason');
    expect(labels('user.created')).toEqual(
      expect.arrayContaining(['Full name', 'Role', 'Department name', 'Signs in at the till only']),
    );
    // The server does not send it, so a condition on it would never hold.
    expect(labels('payment.received')).not.toContain('Status');
    // A sale's own invoice is announced as a new record, never as an invoice sent.
    expect(labels('invoice.created')).not.toContain('Sale');
    expect(labels('invoice.paid')).toContain('Sale');
    expect(labels('session.closed')).toEqual(['User', 'Signed out by']);
  });

  it('offers only what an event with its own message carries', () => {
    const fields = startFields({ event: 'sale.created' }, FIELDS);
    const names = fields.map((field) => field.name);
    expect(names).toContain('net_amount');
    expect(names).not.toContain('note');
    // The record's own label wins for a field both have.
    expect(fields.find((field) => field.name === 'total')?.label).toBe('Order total');
    expect(fields.find((field) => field.name === 'customer_id')).toMatchObject({
      label: 'Customer',
      kind: 'record',
      record: 'Customer',
    });
  });

  it('knows what the fields of a low stock event are', () => {
    const fields = startFields({ event: 'stock.low' }, []);
    expect(fields.map((field) => [field.label, field.kind])).toEqual([
      ['Product', 'record'],
      ['Variant', 'record'],
      ['Product name', 'text'],
      ['Sku', 'text'],
      ['Warehouse', 'record'],
      ['Quantity', 'number'],
      ['Minimum in stock', 'number'],
      ['Quantity to order', 'number'],
      ['Priority', 'text'],
    ]);
  });
});

describe.skipIf(!existsSync(SAMPLES))('against the events the server publishes', () => {
  const samples = existsSync(SAMPLES)
    ? (JSON.parse(readFileSync(SAMPLES, 'utf8')) as Record<string, Sample[]>)
    : {};
  const payloadOf = (event: string) => samples[event]?.[0]?.trigger.payload ?? {};

  it('names the record type the event names', () => {
    for (const event of Object.keys(samples)) {
      const about = recordTypeOfEvent(event);
      if (about) expect(payloadOf(event)['entity_type'] ?? about, event).toBe(about);
    }
  });

  it('lists only fields the event carries, with the kind of value they hold', () => {
    for (const event of Object.keys(samples)) {
      const payload = payloadOf(event);
      // What an event adds to its record is offered only beside a field of the record.
      const offered = startFields({ event }, hasOwnPayload(event) ? [] : [field('id')]);
      const unseen = offered
        .map(({ name }) => name)
        .filter((name) => name !== 'id' && !Object.hasOwn(payload, name));
      const file = SENT_BY[event] ? onServer(SENT_BY[event]) : '';
      const source = !file ? '' : existsSync(file) ? readFileSync(file, 'utf8') : null;
      if (source !== null)
        expect(
          unseen.filter((name) => !source.includes(`"${name}"`)),
          event,
        ).toEqual([]);
      for (const { name, kind } of offered) {
        const value = payload[name];
        if (value === null || value === undefined) continue;
        const held =
          typeof value === 'number' ? 'number' : typeof value === 'boolean' ? 'yes_no' : 'text';
        const shown = kind === 'number' || kind === 'yes_no' ? kind : 'text';
        expect(shown, `${event}: ${name}`).toBe(held);
      }
    }
  });

  it('knows which events tell something their record does not hold', () => {
    expect(tellsMoreThanRecord('sale.created')).toBe(true);
    expect(tellsMoreThanRecord('payroll_run.reversed')).toBe(true);
    // The status before a move is known from the test itself.
    expect(tellsMoreThanRecord('entity.status_changed')).toBe(false);
    expect(tellsMoreThanRecord('entity.created')).toBe(false);
  });

  it('says of every event whether it carries its record', () => {
    for (const event of Object.keys(samples)) {
      if (!recordTypeOfEvent(event)) continue;
      const carriesRecord =
        Boolean(payloadOf(event)['record_change']) && !CHANGE_IN_OWN_WORDS.has(event);
      expect(hasOwnPayload(event), event).toBe(!carriesRecord);
    }
    for (const event of Object.keys(OWN_PAYLOADS)) expect(samples, event).toHaveProperty([event]);
  });

  it.skipIf(!existsSync(ACCOUNT_CHANGES))('offers of an account what is told of it', () => {
    const source = readFileSync(ACCOUNT_CHANGES, 'utf8');
    const record = source.slice(
      source.indexOf('func accountRecord'),
      source.indexOf('return record'),
    );
    const told = [...record.matchAll(/"(\w+)"(?::|\])/g)].map(([, name]) => name!);
    expect(told.length).toBeGreaterThan(10);
    const stored = [...told, 'address', 'must_change_password', 'oidc_subject'].map(field);
    const offered = startFields({ event: 'entity.updated', entityType: 'User' }, stored);
    expect(offered.map(({ name }) => name)).toEqual(told.filter((name) => name !== 'tenant_id'));
    const created = startFields({ event: 'user.created' }, []).map(({ name }) => name);
    expect(created.filter((name) => name !== 'role').sort()).toEqual(
      told.filter((name) => name !== 'tenant_id').sort(),
    );
  });

  it.skipIf(!existsSync(COMPENSATION))('offers none of what an employee is paid', () => {
    const list = readFileSync(COMPENSATION, 'utf8').split('EmployeeCompensationFields = ')[1] ?? '';
    const paid = [...list.matchAll(/"(\w+)"/g)].map(([, name]) => field(name!));
    expect(paid.length).toBeGreaterThan(5);
    expect(startFields({ event: 'employee.hired' }, paid)).toEqual([]);
  });
});
