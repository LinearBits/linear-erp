import { readdirSync, readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { IMPORT_TARGETS } from './importCatalog';
import { targetFor } from './importTarget';

const erpRoot = new URL('../../../../../backend/', import.meta.url);
const schemas = (
  JSON.parse(readFileSync(new URL('docs/entity-schemas.json', erpRoot), 'utf8')) as {
    schemas: Record<string, { properties?: Record<string, unknown>; required?: string[] }>;
  }
).schemas;
const moduleCodes = new Set(
  readdirSync(new URL('internal/modules/', erpRoot), { withFileTypes: true })
    .filter((d) => d.isDirectory())
    .map((d) => d.name),
);

/** What the server lets a row be matched on, by entity. */
const serverMatch = new Map(
  [
    ...readFileSync(
      new URL('internal/modules/export/service/import_targets.go', erpRoot),
      'utf8',
    ).matchAll(/"(\w+)":\s+\{match: \[\]string\{([^}]*)\}/g),
  ].map(([, entity, fields]) => [entity, [...fields!.matchAll(/"(\w+)"/g)].map((m) => m[1])]),
);

function schemaFor(entity: string) {
  return schemas[`Entity_${entity.charAt(0).toUpperCase()}${entity.slice(1).toLowerCase()}`];
}

describe('import catalog', () => {
  it('lists the targets in the order the wizard offers them', () => {
    expect(IMPORT_TARGETS.map((t) => t.id)).toEqual([
      'customers',
      'vendors',
      'employees',
      'departments',
      'products',
      'categories',
      'brands',
      'warehouses',
      'customer-groups',
      'booking-services',
      'projects',
    ]);
  });

  it('has unique targets on modules that exist', () => {
    const ids = IMPORT_TARGETS.map((t) => t.id);
    expect(new Set(ids).size).toBe(ids.length);
    for (const target of IMPORT_TARGETS) {
      for (const code of target.backendModules) expect(moduleCodes, target.id).toContain(code);
    }
  });

  it('names one record of each target for counts', () => {
    for (const target of IMPORT_TARGETS) {
      expect(target.one, target.id).toBe(target.one.toLowerCase());
      expect(target.one, target.id).not.toBe(target.label.toLowerCase());
      expect(target.label.toLowerCase().startsWith(target.one.slice(0, -1)), target.id).toBe(true);
    }
  });

  it('offers tax and insurance numbers only to people who may set pay', () => {
    const employees = IMPORT_TARGETS.find((t) => t.id === 'employees')!;
    const keys = (can: (permission: string) => boolean) =>
      targetFor(employees, can).fields.map((f) => f.key);
    expect(keys(() => true)).toEqual(
      expect.arrayContaining(['tax_id', 'social_security_number', 'nationality']),
    );
    const without = keys((permission) => permission !== 'employeecompensation:edit');
    expect(without).toContain('nationality');
    expect(without).not.toContain('tax_id');
    expect(without).not.toContain('social_security_number');
  });

  it('recognises a record that is already there by the fields the server allows', () => {
    expect(serverMatch.size).toBe(IMPORT_TARGETS.length);
    for (const target of IMPORT_TARGETS) {
      expect(target.match, target.id).toEqual(serverMatch.get(target.entity));
      const keys = target.fields.map((f) => f.key);
      for (const key of target.match) expect(keys, target.id).toContain(key);
    }
  });

  it("imports a product's reorder level into the field the catalog reads and edits", () => {
    const products = IMPORT_TARGETS.find((t) => t.id === 'products');
    expect(products?.fields.find((f) => f.label === 'Reorder at')?.key).toBe('reorder_level');
  });

  it('imports only fields the entity has, and asks for every field it requires', () => {
    for (const target of IMPORT_TARGETS) {
      const schema = schemaFor(target.entity);
      expect(schema, `${target.id}: no entity ${target.entity}`).toBeTruthy();
      const keys = target.fields.map((f) => f.key);
      expect(new Set(keys).size, `${target.id} repeats a field`).toBe(keys.length);
      for (const key of keys) {
        expect(schema?.properties ?? {}, `${target.id}: no field ${key}`).toHaveProperty([key]);
      }
      const required = (schema?.required ?? []).filter((k) => k !== 'id');
      for (const key of required) {
        expect(
          target.fields.find((f) => f.key === key)?.required,
          `${target.id}: ${key} is required by the server`,
        ).toBe(true);
      }
    }
  });
});
