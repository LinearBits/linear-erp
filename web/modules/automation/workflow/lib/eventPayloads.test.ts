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

/** Where the server sends what the samples leave out: words people wrote, and all of an account. */
const SENT_BY: Readonly<Record<string, string>> = {
  'approval.decided': 'platform/approvalchain/events.go',
  'expense.recorded': 'modules/finance/service/expense_paid.go',
  'expense.rejected': 'modules/finance/service/expense_approval_decisions.go',
  'fiscal_period.reopened': 'modules/finance/service/fiscal_period.go',
  'journal.reversed': 'modules/finance/service/journal_reverse.go',
  'pos.cash.adjusted': 'modules/pos/types/entities.go',
  'pos.session.variance_exceeded': 'modules/pos/service/session_close_effects.go',
  'sale.created': 'modules/sales/service/service_sale_core.go',
  'sale.voided': 'modules/sales/service/service_impl_void.go',
  'stock.adjusted': 'modules/inventory/service/stock_adjustment_approval.go',
  'user.created': 'modules/auth/users/announce.go',
  'user.status_changed': 'modules/auth/users/announce.go',
  'workflow.run.failed': 'modules/workflow/service/workflow/run_events.go',
};

/** Events that carry their whole record, which the samples show with a few fields only. */
const WHOLE_RECORD: ReadonlySet<string> = new Set([
  'payroll_run.created',
  'payslip.finalized',
  'purchase_order.received',
  'stock_count.approved',
  'stock_count.submitted',
]);

interface Sample {
  readonly trigger: { readonly payload?: Readonly<Record<string, unknown>> };
}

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
    expect(labels('expense.rejected')).toEqual(['Amount', 'Reason']);
    expect(labels('sale.voided')).toContain('Reason');
    expect(labels('user.created')).toEqual(
      expect.arrayContaining(['Full name', 'Role', 'Department name', 'Signs in at the till only']),
    );
    // The server does not send it, so a condition on it would never hold.
    expect(labels('payment.received')).not.toContain('Status');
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
    for (const [event, names] of Object.entries(OWN_PAYLOADS)) {
      const payload = payloadOf(event);
      const unseen = names.split(' ').filter((name) => !Object.hasOwn(payload, name));
      const file = SENT_BY[event] ? onServer(SENT_BY[event]) : '';
      const source = !file ? '' : existsSync(file) ? readFileSync(file, 'utf8') : null;
      if (source !== null)
        expect(
          unseen.filter((name) => !source.includes(`"${name}"`)),
          event,
        ).toEqual([]);
      for (const field of startFields({ event }, [])) {
        const value = payload[field.name];
        if (value === null || value === undefined) continue;
        const held =
          typeof value === 'number' ? 'number' : typeof value === 'boolean' ? 'yes_no' : 'text';
        const shown = field.kind === 'number' || field.kind === 'yes_no' ? field.kind : 'text';
        expect(shown, `${event}: ${field.name}`).toBe(held);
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

  it('leaves out no event that does not carry its record', () => {
    for (const event of Object.keys(samples)) {
      if (!recordTypeOfEvent(event)) continue;
      const payload = payloadOf(event);
      if (!payload['record_change'] && !event.startsWith('company.') && !WHOLE_RECORD.has(event))
        expect(hasOwnPayload(event), event).toBe(true);
    }
  });
});
