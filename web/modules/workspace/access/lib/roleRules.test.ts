import { readFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { describe, expect, it } from 'vitest';
import { FIELD_GROUPS } from './fieldGroups';
import { permissionAreas, resourceLabel } from './permissionAreas';
import {
  areaChanges,
  baseAllows,
  fieldAccess,
  fieldsSentence,
  groupAccess,
  looseFieldRules,
  needsBranches,
  parseRoleSettings,
  recordsSentence,
  roleAllows,
  roleSettingsPayload,
  sameSettings,
  setAllowed,
  setFieldAccess,
} from './roleRules';

const stored = {
  role_id: 'r1',
  base_role_type: 'manager',
  base_permissions: { '*': ['view'], product: ['view', 'edit'], sale: ['*'] },
  permissions: [
    { resource: 'products', action: 'update', granted: false },
    { resource: 'customer', action: 'create', granted: true },
  ],
  data_scope: { type: 'own', records: ['customer'] },
  field_rules: [{ resource: 'customer', field: 'credit_limit', access: 'read_only' }],
  restrictions: [{ resource: '*', action: 'delete' }],
};

describe('role settings', () => {
  const settings = parseRoleSettings(stored);

  it('keeps what a role takes away from the built-in role through a save', () => {
    expect(roleAllows(settings, 'product', 'edit')).toBe(false);
    expect(roleSettingsPayload(settings)).toEqual({
      permissions: [
        { resource: 'product', action: 'edit', granted: false },
        { resource: 'customer', action: 'create', granted: true },
      ],
      data_scope: { type: 'own', records: ['customer'] },
      field_rules: [{ resource: 'customer', field: 'credit_limit', access: 'read_only' }],
      restrictions: [{ resource: '*', action: 'delete' }],
    });
  });

  it('reads the built-in role the way the server does', () => {
    expect(baseAllows(settings, 'invoice', 'view')).toBe(true);
    expect(baseAllows(settings, 'invoice', 'edit')).toBe(false);
    // The area's own row replaces the one for everything.
    expect(baseAllows(settings, 'product', 'delete')).toBe(false);
    expect(baseAllows(settings, 'sale', 'void')).toBe(true);
  });

  it('records only what differs from the built-in role', () => {
    const back = setAllowed(settings, 'product', 'edit', true);
    expect(back.permissions.some((p) => p.resource === 'product')).toBe(false);
    const more = setAllowed(back, 'product', 'delete', true);
    expect(more.permissions).toContainEqual({
      resource: 'product',
      action: 'delete',
      granted: true,
    });
    expect(sameSettings(setAllowed(more, 'product', 'delete', false), back)).toBe(true);
    expect(areaChanges(settings).map((c) => [c.label, c.allows, c.refuses])).toEqual([
      ['Customers', ['create'], []],
      ['Products', [], ['edit']],
    ]);
  });

  it('sends record types only for a role on its own records', () => {
    expect(roleSettingsPayload({ ...settings, scope: 'locations' })['data_scope']).toEqual({
      type: 'locations',
    });
    expect(recordsSentence(settings)).toBe(
      'Only their own records: their employee record, sales orders, invoices and customers.',
    );
  });

  it('sets a group of fields together and lists the ones on their own', () => {
    const cost = FIELD_GROUPS.find((g) => g.id === 'cost');
    if (!cost) throw new Error('no cost group');
    const hidden = setFieldAccess(settings.fields, cost.fields, 'hidden');
    expect(groupAccess(hidden, cost)).toBe('hidden');
    expect(looseFieldRules(hidden)).toEqual(settings.fields);
    expect(fieldsSentence({ ...settings, fields: hidden })).toBe(
      'Hides what products cost. Shows but does not let change credit limit on customers.',
    );
    const partly = setFieldAccess(hidden, cost.fields.slice(0, 1), 'shown');
    expect(groupAccess(partly, cost)).toBe('mixed');
    expect(fieldAccess(partly, { resource: 'product', field: 'cost_price' })).toBe('shown');
    expect(looseFieldRules(partly)).toHaveLength(cost.fields.length);
    expect(setFieldAccess(hidden, cost.fields, 'shown')).toEqual(settings.fields);
  });

  it('knows a role that asks for branches however it is stored', () => {
    expect(needsBranches('{"type":"locations"}')).toBe(true);
    expect(needsBranches({ type: 'locations' })).toBe(true);
    expect(needsBranches('{"type":"own","records":["customer"]}')).toBe(false);
    expect(needsBranches(null)).toBe(false);
    expect(needsBranches('not json')).toBe(false);
  });
});

it('names every area in words', () => {
  const areas = permissionAreas(['serverlessfunction']);
  expect(areas.find((a) => a.value === 'journalentry')?.label).toBe('Journal entries');
  expect(areas.find((a) => a.value === 'stockcount')?.label).toBe('Stock counts');
  expect(areas.find((a) => a.value === 'category')?.label).toBe('Categories');
  expect(areas.find((a) => a.value === 'payrollrun')?.label).toBe('Payroll runs');
  expect(areas.find((a) => a.value === 'salesdelivery')?.label).toBe('Sales deliveries');
  expect(areas.some((a) => a.value === 'serverlessfunction')).toBe(true);
  expect(new Set(areas.map((a) => a.value)).size).toBe(areas.length);
  expect(resourceLabel('invoices')).toBe('Invoices');
  // One long word is a code nobody has named.
  const unnamed = areas.filter(
    (a) => a.value !== 'serverlessfunction' && /^\S{14,}$/.test(a.label),
  );
  expect(unnamed).toEqual([]);
});

it('offers only fields the records have', () => {
  const doc = JSON.parse(
    readFileSync(
      resolve(import.meta.dirname, '../../../../../backend/docs/entity-schemas.json'),
      'utf8',
    ),
  ) as Record<string, never>;
  const schemas = ((doc['components'] as Record<string, unknown> | undefined)?.['schemas'] ??
    doc['schemas'] ??
    doc) as Record<string, { readonly properties?: Record<string, unknown> }>;
  for (const { resource, field } of FIELD_GROUPS.flatMap((g) => g.fields)) {
    const name = `Entity_${resource[0]?.toUpperCase()}${resource.slice(1)}`;
    expect(schemas[name]?.properties, `${resource}.${field}`).toHaveProperty(field);
  }
});
