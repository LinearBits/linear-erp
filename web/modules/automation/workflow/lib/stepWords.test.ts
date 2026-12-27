import { describe, expect, it } from 'vitest';
import { stepSummary } from './stepWords';
import type { WorkflowNodeData } from './types';

const action = (actionType: string, params: Record<string, unknown>) =>
  stepSummary('action', { title: '', actionType, params });
const step = (data: Partial<WorkflowNodeData>): WorkflowNodeData => ({ title: '', ...data });

describe('what a step is set to do, in words', () => {
  it('names the record an action works on and who hears from it', () => {
    expect(action('create_record', { entityType: 'SalesOrder' })).toBe('Creates a sales order');
    expect(action('find_record', { entityType: 'Invoice' })).toBe('Finds invoices');
    expect(action('find_record', { entityType: 'Invoice', entityId: '{{entity.id}}' })).toBe(
      'Finds an invoice',
    );
    expect(action('record_action', { entityType: 'PurchaseOrder', action: 'approve' })).toBe(
      'Approve: purchase order',
    );
    expect(action('notify', { title: 'Order {{entity.order_number}}', role: 'manager' })).toBe(
      '“Order ‹Order number›” to every manager',
    );
    expect(action('business_rule', { ruleKey: 'sales.credit_check' })).toBe('Sales credit check');
    expect(action('update_record', {})).toBe('Not set up yet');
  });

  it('says who hears of it without showing the code of a role or a person', () => {
    const to = (params: Record<string, unknown>) => action('notify', { title: 'Hi', ...params });
    expect(to({ role: 'custom:7f3a' })).toBe('“Hi” to a role your company made');
    expect(to({ role: '{{entity.role}}', userId: 'u-1' })).toBe('“Hi” to one person');
    expect(to({ userId: 'u-1' })).toBe('“Hi” to one person');
    expect(to({ role: ' ' })).toBe('“Hi”');
  });

  it('shows what other actions were given, and says when that is still missing', () => {
    expect(action('record_action', { entityType: 'Invoice' })).toBe('Not set up yet');
    expect(action('record_action', { action: 'approve' })).toBe('Not set up yet');
    expect(action('http_request', { url: 'https://shop.example/hook' })).toBe(
      'POST https://shop.example/hook',
    );
    expect(action('http_request', { url: 'https://shop.example/hook', method: 'PUT' })).toBe(
      'PUT https://shop.example/hook',
    );
    expect(action('http_request', { method: 'PUT' })).toBe('Not set up yet');
    expect(action('generate_report', {})).toBe('Not set up yet');
    expect(action('send_email', { to: 'mona@shop.example' })).toBe('mona@shop.example');
    expect(action('send_email', {})).toBe('Not set up yet');
  });

  it('says how long a step waits and what a script starts with', () => {
    expect(stepSummary('delay', step({ delayAmount: '2', delayUnit: 'd' }))).toBe('Wait 2 days');
    expect(stepSummary('delay', step({ delayAmount: 1, delayUnit: 'd' }))).toBe('Wait 1 day');
    expect(stepSummary('delay', step({ delayAmount: 1.5, delayUnit: 'h' }))).toBe('Wait 1.5 hours');
    expect(stepSummary('delay', step({ delayAmount: '0', delayUnit: 'd' }))).toBe(
      'Set how long to wait',
    );
    expect(stepSummary('delay', step({ delayAmount: '' }))).toBe('Set how long to wait');
    expect(stepSummary('script', step({ scriptCode: '\n  return 1;\n}' }))).toBe('return 1;');
    expect(stepSummary('script', step({ scriptCode: ' ' }))).toBe('Empty script');
    expect(stepSummary('script', step({ scriptLanguage: 'expression' }))).toBe('Empty expression');
  });

  it('reads a condition, a branch and a start as sentences, not as code', () => {
    expect(
      stepSummary(
        'condition',
        step({
          conditions: {
            source: '',
            match: 'all',
            lines: [{ field: 'total', compare: 'gt', value: { from: 'fixed', value: 1000 } }],
          },
        }),
      ),
    ).toBe('Total is more than 1,000');
    expect(
      stepSummary('condition', step({ conditions: { source: '', match: 'all', lines: [] } })),
    ).toBe('Add a condition');
    expect(stepSummary('condition', step({ expression: 'size(lines) > 3' }))).toBe(
      'size(lines) > 3',
    );
    expect(stepSummary('branch', step({ selector: '{{entity.status}}' }))).toBe('By status');
    expect(stepSummary('branch', step({ selector: '{{entity.total > 5}}' }))).toBe('By a value');
    expect(stepSummary('trigger', step({ event: 'entity.created', entityType: 'Lead' }))).toBe(
      'When a lead is created',
    );
  });
});
