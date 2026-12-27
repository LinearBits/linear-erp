import { describe, expect, it } from 'vitest';
import type { CatalogTrigger } from './automationCatalog';
import {
  eventChoices,
  momentOfEvent,
  momentOfPlace,
  keptMoments,
  recordMoments,
  startKindOf,
  startWords,
} from './startEvents';
import { CUSTOM_CRON_EVENT, MANUAL_EVENT } from './stepKinds';

const erp = (eventName: string, module: string, moduleEnabled = true): CatalogTrigger => ({
  type: 'erp',
  eventName,
  label: eventName,
  category: 'erp',
  module,
  moduleEnabled,
});
const title = (code: string) =>
  ({ finance: 'Finance', sales: 'Sales', payroll: 'Payroll' })[code] ?? code;

describe('startEvents', () => {
  it('sorts every event into one way to start', () => {
    expect(startKindOf('entity.voided')).toBe('record');
    expect(startKindOf('cron.daily')).toBe('schedule');
    expect(startKindOf(MANUAL_EVENT)).toBe('manual');
    expect(startKindOf('webhook.received')).toBe('webhook');
    // The list of workflows names these two in a way of its own.
    expect(startKindOf('scheduled')).toBe('schedule');
    expect(startKindOf('http_webhook')).toBe('webhook');
    expect(startKindOf('invoice.paid')).toBe('event');
    expect(startKindOf('')).toBe('event');
  });

  it('offers the events by app in words, and those of apps that are off last', () => {
    expect(
      eventChoices(
        [
          erp('payroll_run.paid', 'payroll', false),
          erp('sale.created', 'sales'),
          erp('invoice.paid', 'finance'),
          erp('invoice.created', 'finance'),
          erp('entity.created', ''),
          { type: 'manual', label: 'Manual run', category: 'trigger', moduleEnabled: true },
        ],
        title,
      ),
    ).toEqual([
      { value: 'invoice.created', label: 'Invoice created', group: 'Finance' },
      { value: 'invoice.paid', label: 'Invoice paid', group: 'Finance' },
      { value: 'sale.created', label: 'Sale created', group: 'Sales' },
      {
        value: 'payroll_run.paid',
        label: 'Payroll run paid',
        group: 'Payroll',
        note: 'app turned off',
      },
    ]);
  });

  it('offers only what can happen to a record of the type, and what is already chosen', () => {
    const place = {
      moments: [
        { key: 'record.sale.create', when: '' },
        { key: 'record.sale.void', when: '' },
      ],
    };
    const events = (current: string) => recordMoments(place, current).map(({ event }) => event);
    expect(events('entity.created')).toEqual(['entity.created', 'entity.voided']);
    expect(events('entity.archived')).toContain('entity.archived');
    expect(recordMoments(undefined, '')).toHaveLength(7);
  });

  it('offers what an app tells of the records it keeps to itself', () => {
    const events = (hasStatus: boolean, current = '') =>
      keptMoments(hasStatus, current).map(({ event }) => event);
    expect(events(true)).toEqual([
      'entity.created',
      'entity.updated',
      'entity.status_changed',
      'entity.deleted',
    ]);
    expect(events(false)).not.toContain('entity.status_changed');
    expect(events(false, 'entity.status_changed')).toContain('entity.status_changed');
  });

  it('says how a workflow starts in a sentence', () => {
    expect(startWords({ event: 'entity.created', entityType: 'SalesOrder' })).toBe(
      'When a sales order is created',
    );
    expect(
      startWords({
        event: 'entity.status_changed',
        entityType: 'Invoice',
        toStatus: 'partially_paid',
      }),
    ).toBe('When an invoice moves to Partially paid');
    expect(startWords({ event: 'entity.status_changed', entityType: 'Invoice' })).toBe(
      'When an invoice changes status',
    );
    expect(startWords({ event: 'product.price_changed' })).toBe(
      'When the price of a product changes',
    );
    expect(startWords({ event: 'customer.credit_limit_exceeded' })).toBe(
      'When the credit limit of a customer is exceeded',
    );
    expect(startWords({ event: CUSTOM_CRON_EVENT, cron: '0 8 * * *' })).toBe('Every day at 08:00');
    expect(startWords({ event: '' })).toBe('Choose how it starts');
  });

  it('reads an event of an app as somebody would say it', () => {
    const said = (event: string) => startWords({ event });
    expect(said('payment.sent')).toBe('When a payment is sent');
    expect(said('rfq.sent')).toBe('When an RFQ is sent');
    expect(said('rma.received')).toBe('When an RMA request is received');
    expect(said('order.approved')).toBe('When a purchase order is approved');
    expect(said('leave.approved')).toBe('When a leave request is approved');
    expect(said('leave.requested')).toBe('When somebody asks for leave');
    expect(said('journal.posted')).toBe('When a journal entry is posted');
    expect(said('approval.requested')).toBe('When somebody asks for approval');
    expect(said('auth.login.failed')).toBe('When a sign-in fails');
    expect(said('stock.updated')).toBe('When the stock of a product changes');
  });

  it('knows which moment of a record a place of a rule and an event stand for', () => {
    expect(momentOfPlace('record.salesorder.create')?.event).toBe('entity.created');
    expect(momentOfPlace('record.salesorder.void')?.words).toBe('is voided');
    expect(momentOfPlace('action.confirmSalesOrder')).toBeUndefined();
    expect(momentOfPlace('sales.credit_check')).toBeUndefined();
    expect(momentOfEvent('invoice.created')?.moment).toBe('create');
    expect(momentOfEvent('entity.status_changed')?.moment).toBe('status');
    expect(momentOfEvent('invoice.paid')).toBeUndefined();
    // The stock of a product changed, not the product.
    expect(momentOfEvent('stock.updated')).toBeUndefined();
  });
});
