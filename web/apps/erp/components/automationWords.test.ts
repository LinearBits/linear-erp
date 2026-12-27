import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import {
  BUILT_IN_RULES,
  decisionWords,
  outcomeWords,
  recordNoun,
  roleWords,
  ruleName,
  runWords,
  triggerWords,
  versionWords,
  withArticle,
} from './automationWords';

const CATALOG = '../../../../backend/internal/modules/workflow/logic/catalog';
const serverTitles = Object.fromEntries(
  ['catalog.go', 'catalog_extended.go', 'catalog_commerce_policies.go'].flatMap((file) =>
    [
      ...readFileSync(resolve(__dirname, CATALOG, file), 'utf8').matchAll(
        /\bKey:\s*"([^"]+)",\s*Title:\s*"([^"]+)"/g,
      ),
    ].map(([, key = '', title = '']) => [key, title]),
  ),
);

describe('the names of rules', () => {
  it('are the titles of the server’s catalog, every one', () => {
    expect(Object.keys(serverTitles).length).toBeGreaterThan(30);
    expect(BUILT_IN_RULES).toEqual(serverTitles);
  });

  it('say where a rule of the company’s own stands', () => {
    expect(ruleName('sales.credit_check')).toBe('Sales credit check');
    expect(ruleName('record.salesorder.create', 'SalesOrder')).toBe(
      'Your rule for when a sales order is created',
    );
    expect(ruleName('record.invoice.status', 'Invoice')).toBe(
      'Your rule for when an invoice changes status',
    );
    expect(ruleName('record.vendor.create', 'SalesOrder')).toBe(
      'Your rule for when a record is created',
    );
    expect(ruleName('custom.delivery_zones')).toBe('Delivery zones');
    expect(ruleName('action.approveSalesOrder')).toBe('Your rule before: approve sales order');
  });

  it('say whose version decided', () => {
    expect(versionWords('company_published', 4)).toBe('your version 4');
    expect(versionWords('tenant', 2)).toBe('the workspace’s version');
  });
});

describe('the names of records', () => {
  it('are the words of their screens', () => {
    expect(recordNoun('SalesOrder')).toBe('sales order');
    expect(recordNoun('SalesDelivery')).toBe('delivery');
    expect(recordNoun('ApprovalWorkflow')).toBe('approval request');
  });

  it('take the article they are spoken with', () => {
    expect(
      ['invoice', 'unit of measure', 'user', 'RFQ', 'RMA request', 'refund'].map(withArticle),
    ).toEqual([
      'an invoice',
      'a unit of measure',
      'a user',
      'an RFQ',
      'an RMA request',
      'a refund',
    ]);
  });
});

describe('what a rule answered', () => {
  const run = (output: unknown, status = 'completed', error = '') => ({ status, output, error });

  it('reads as a refusal with its reason, whatever way it says no', () => {
    for (const allowed of [false, 'no', 'No', 'false', '0']) {
      expect(decisionWords(run({ allowed, message: 'Too much discount' }))).toEqual({
        label: 'Refused',
        tone: 'bad',
        detail: 'Too much discount',
      });
    }
  });

  it('names the roles it asks for in words', () => {
    expect(decisionWords(run({ require_role: ['store_manager', 'accountant'] })).label).toBe(
      'Only for store manager or accountant',
    );
    expect(roleWords('store_manager')).toBe('store manager');
    expect(roleWords('store_manager, accountant, admin')).toBe(
      'store manager, accountant, or admin',
    );
    expect(roleWords(null)).toBe('');
  });

  it('lists what it filled in by field, and no ids', () => {
    const label = (field: string) => ({ customer_group_id: 'Customer group' })[field] ?? field;
    const words = decisionWords(
      run({
        allowed: true,
        set: {
          priority: 'high',
          on_hold: true,
          customer_group_id: '0a1b2c3d-1111-4222-8333-444455556666',
        },
      }),
      label,
    );
    expect(words).toEqual({
      label: 'Filled in',
      tone: 'accent',
      detail: 'priority: high, on_hold: yes, Customer group',
    });
  });

  it('is allowed otherwise, and says so when the rule could not run', () => {
    expect(decisionWords(run(null))).toEqual({ label: 'Allowed', tone: 'good', detail: '' });
    expect(decisionWords(run(null, 'error', 'no such field'))).toEqual({
      label: 'Could not check',
      tone: 'bad',
      detail: 'no such field',
    });
  });

  it('has words for the outcomes records store, and reads others as they are', () => {
    expect(outcomeWords('manager_required').label).toBe('Needs a manager');
    expect(outcomeWords('auto_approved').label).toBe('Approved without asking anyone');
    expect(outcomeWords('block').tone).toBe('bad');
    expect(outcomeWords('net_30').label).toBe('Net 30');
    expect(outcomeWords('').label).toBe('Applied');
  });
});

describe('workflows and their runs', () => {
  it('say what starts them', () => {
    expect(triggerWords('sales_order.created')).toBe('When a sales order is created');
    expect(triggerWords('entity.updated', 'Invoice')).toBe('When an invoice is changed');
    expect(triggerWords('sales_order.confirmed')).toBe('When a sales order is confirmed');
    expect(triggerWords('stock.low')).toBe('When stock runs low');
    expect(triggerWords('scheduled')).toBe('On a schedule');
    expect(triggerWords('http_webhook')).toBe('When another system calls it');
    expect(triggerWords('webhook.created')).toBe('When a webhook is created');
    expect(triggerWords('')).toBe('Started by hand');
  });

  it('read an event of an app as somebody would say it', () => {
    expect(triggerWords('rfq.sent')).toBe('When an RFQ is sent');
    expect(triggerWords('order.approved')).toBe('When a purchase order is approved');
    expect(triggerWords('product.price_changed')).toBe('When the price of a product changes');
    expect(triggerWords('payment.status_changed')).toBe('When a payment changes status');
    expect(triggerWords('leave.requested')).toBe('When somebody asks for leave');
  });

  it('say how they ended, and whether they still move', () => {
    expect(runWords('error')).toMatchObject({ label: 'Failed', tone: 'bad', live: false });
    expect(runWords('executing')).toMatchObject({ label: 'Running', live: true });
    expect(runWords('Waiting')).toMatchObject({ label: 'Waiting', live: true });
    expect(runWords(undefined).label).toBe('Unknown');
  });
});
