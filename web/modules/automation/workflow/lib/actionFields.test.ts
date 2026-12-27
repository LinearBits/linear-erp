import { describe, expect, it } from 'vitest';
import { shownFields, unfinishedSettings } from './actionFields';
import { getAction } from './actions';
import type { CatalogLifecycleAction } from './automationCatalog';
import type { WorkflowNode } from './types';

const lifecycle = (
  entityType: string,
  action: string,
  reason?: CatalogLifecycleAction['reason'],
): CatalogLifecycleAction => ({
  entityType,
  action,
  reason,
  module: 'sales',
  moduleEnabled: true,
});
const LIFECYCLES = [
  lifecycle('SalesOrder', 'confirm'),
  lifecycle('Invoice', 'send', 'optional'),
  lifecycle('Invoice', 'void', 'required'),
];
const step = (actionType: string, params: Record<string, unknown>): WorkflowNode => ({
  id: 'n1',
  type: 'action',
  position: { x: 0, y: 0 },
  data: { title: 'Step', actionType, params },
});
const missing = (actionType: string, params: Record<string, unknown>) =>
  unfinishedSettings([step(actionType, params)], LIFECYCLES).map(({ field }) => field);

describe('the fields an action asks for', () => {
  const reason = (params: Record<string, unknown>, known = LIFECYCLES) =>
    shownFields(getAction('record_action')!, params, known).find(({ name }) => name === 'reason');

  it('asks for a reason only where the app takes one, and insists where it must have one', () => {
    expect(reason({ entityType: 'SalesOrder', action: 'confirm' })).toBeUndefined();
    expect(reason({ entityType: 'Invoice', action: 'send' })?.required).toBeUndefined();
    expect(reason({ entityType: 'invoice', action: 'void' })?.required).toBe(true);
  });

  it('keeps a reason that is stored, and the field while nobody knows the action', () => {
    expect(
      reason({ entityType: 'SalesOrder', action: 'confirm', reason: 'By phone' }),
    ).toBeDefined();
    expect(reason({ entityType: 'SalesOrder', action: 'confirm' }, [])).toBeDefined();
  });
});

describe('unfinishedSettings', () => {
  it('finds who approves and who steps in later', () => {
    const approval = (params: Record<string, unknown>) =>
      missing('request_approval', { title: 'Approve it', ...params });
    expect(approval({ approverType: 'role' })).toEqual(['approverRole']);
    expect(approval({ approverType: 'user', approverRole: 'manager' })).toEqual(['approverUserId']);
    const byManager = { approverType: 'role', approverRole: 'manager' };
    expect(approval(byManager)).toEqual([]);
    expect(approval({ ...byManager, escalateAfterHours: '24' })).toEqual(['escalateToRole']);
    expect(approval({ ...byManager, escalateAfterHours: 0 })).toEqual([]);
  });

  it('finds the reason an app does not go on without', () => {
    const invoice = { entityType: 'Invoice', entityId: '{{entity.id}}' };
    expect(missing('record_action', { ...invoice, action: 'void' })).toEqual(['reason']);
    expect(missing('record_action', { ...invoice, action: 'void', reason: 'Twice' })).toEqual([]);
    expect(missing('record_action', { ...invoice, action: 'send' })).toEqual([]);
  });

  it('leaves what the server reports itself to the server', () => {
    expect(missing('notify', {})).toEqual([]);
    expect(missing('record_action', { entityType: 'Invoice' })).toEqual([]);
  });
});
