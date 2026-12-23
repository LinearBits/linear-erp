import { describe, expect, it } from 'vitest';
import {
  auditText,
  resultLabel,
  actionLabel,
  actionTone,
  actorName,
  auditCsvRows,
  auditDiff,
  auditPeriodFilter,
  auditViewFilter,
  formatAuditValue,
  permissionChanges,
  recordLink,
  recordTypeLabel,
  timeAgo,
} from './auditLog';

describe('audit labels', () => {
  it('names actions and tones them', () => {
    expect(actionLabel('create')).toBe('Created');
    expect(actionLabel('update')).toBe('Changed');
    expect(actionLabel('void_sale')).toBe('Void sale');
    expect(actionLabel('user_role.assigned')).toBe('User role assigned');
    expect(actionTone('delete')).toBe('bad');
    expect(actionTone('void_sale')).toBe('warn');
    expect(actionTone('login')).toBe('neutral');
    expect(['enable', 'disable', 'roll'].map(actionLabel)).toEqual([
      'Switched on',
      'Switched off',
      'Replaced',
    ]);
    expect(actionTone('disable')).toBe('warn');
  });

  it('names the actor and the record type', () => {
    expect(actorName({ user_name: 'Mona', user_email: 'm@x.io' })).toBe('Mona');
    expect(actorName({ user_email: 'm@x.io' })).toBe('m@x.io');
    expect(actorName({ actor_id: 'system' })).toBe('System');
    expect(recordTypeLabel('SalesOrder')).toBe('Sales order');
    expect(recordTypeLabel('invoice')).toBe('Invoice');
    expect(recordTypeLabel('')).toBe('Record');
    expect(['ApiKey', 'IPAllowlist', 'SingleSignOn', 'Module'].map(recordTypeLabel)).toEqual([
      'API key',
      'Address allow-list',
      'Single sign-on',
      'Module',
    ]);
  });

  it('links records whose screens exist', () => {
    expect(recordLink('Invoice', 'i-1')).toBe('/erp/sales/invoices?record=i-1');
    expect(recordLink('sales_order', 'o-1')).toBe('/erp/sales/orders?record=o-1');
    expect(recordLink('Widget', 'w-1')).toBeNull();
    expect(recordLink('Invoice', '')).toBeNull();
  });
});

describe('audit filters', () => {
  it('filters views on indexed fields and periods on created_at', () => {
    expect(auditViewFilter('update')).toEqual({ action: 'update' });
    expect(auditViewFilter('serious')).toEqual({ severity: { $in: ['high', 'critical'] } });
    expect(auditViewFilter('all')).toEqual({});
    const now = new Date('2026-11-28T12:00:00Z');
    expect(auditPeriodFilter('24h', now)).toEqual({
      created_at: { $gte: '2026-11-27T12:00:00.000Z' },
    });
    expect(auditPeriodFilter('all', now)).toEqual({});
  });
});

describe('auditDiff', () => {
  it('reads the ERP change list, skipping bookkeeping fields', () => {
    const diff = auditDiff({
      changes: [
        { field: 'status', old_value: 'draft', new_value: 'sent' },
        { field: 'updated_at', old_value: 'a', new_value: 'b' },
        { field: 'total', old_value: 10, new_value: 12.5 },
      ],
    });
    expect(diff).toEqual({
      kind: 'diff',
      changes: [
        { field: 'status', label: 'Status', before: 'draft', after: 'sent' },
        { field: 'total', label: 'Total', before: '10', after: '12.5' },
      ],
    });
  });

  it('reads a JSON string, a before/after pair, and a field map', () => {
    expect(
      auditDiff({ changes: '[{"field":"name","old_value":null,"new_value":"Mugs"}]' }),
    ).toMatchObject({
      kind: 'diff',
      changes: [{ before: '—', after: 'Mugs' }],
    });
    expect(
      auditDiff({ changes: { before: { name: 'A', price: 1 }, after: { name: 'B', price: 1 } } }),
    ).toMatchObject({ kind: 'diff', changes: [{ field: 'name', before: 'A', after: 'B' }] });
    expect(auditDiff({ changes: { is_active: { old: true, new: false } } })).toMatchObject({
      kind: 'diff',
      changes: [{ before: 'Yes', after: 'No' }],
    });
  });

  it('falls back to the values a create recorded', () => {
    expect(
      auditDiff({ changes: null, metadata: { id: 'x', name: 'Mugs', price: 4, notes: '' } }),
    ).toEqual({
      kind: 'values',
      values: [
        { field: 'name', label: 'Name', value: 'Mugs' },
        { field: 'price', label: 'Price', value: '4' },
      ],
    });
    expect(auditDiff({})).toEqual({ kind: 'none' });
  });

  it('formats values on one line', () => {
    expect(formatAuditValue(null)).toBe('—');
    expect(formatAuditValue({ a: 1 })).toBe('{"a":1}');
    expect(formatAuditValue('x'.repeat(10), 5)).toBe('xxxx…');
  });
});

describe('permissionChanges', () => {
  it('lists granted and removed actions per resource', () => {
    const out = permissionChanges({
      added: { invoices: ['view', 'edit'] },
      removed: { payroll_runs: { view: true, approve: false } },
    });
    expect(out.added).toEqual([{ resource: 'Invoices', actions: 'view, edit' }]);
    expect(out.removed).toEqual([{ resource: 'Payroll runs', actions: 'view' }]);
    expect(permissionChanges(null)).toEqual({ added: [], removed: [] });
  });
});

describe('audit time and export', () => {
  it('says how long ago', () => {
    const now = new Date('2026-11-28T12:00:00Z');
    expect(timeAgo('2026-11-28T11:59:50Z', now)).toBe('just now');
    expect(timeAgo('2026-11-28T11:55:00Z', now)).toMatch(/5/);
    expect(timeAgo('nope', now)).toBe('');
  });

  it('exports one row per entry', () => {
    expect(
      auditCsvRows([
        {
          created_at: 't',
          user_name: 'Mona',
          action: 'update',
          entity_type: 'Invoice',
          status: 'success',
        },
      ])[0],
    ).toEqual(['t', 'Mona', '', 'update', 'Invoice', '', '', 'success', '', '']);
  });
});

describe('auditText and resultLabel', () => {
  it('reads trimmed strings only', () => {
    expect(auditText('  bob ')).toBe('bob');
    expect(auditText(42)).toBe('');
    expect(auditText(null)).toBe('');
  });

  it('names how an entry turned out', () => {
    expect(resultLabel('success')).toBe('Succeeded');
    expect(resultLabel('failed')).toBe('Failed');
    expect(resultLabel('')).toBe('Action');
  });
});
