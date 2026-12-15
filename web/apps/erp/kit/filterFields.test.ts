import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { filterFieldsFor, isFilterable } from './filterFields';

const metadata = JSON.parse(
  readFileSync(
    new URL('../../../../backend/docs/openapi-metadata.json', import.meta.url),
    'utf8',
  ),
) as { filter_fields: Record<string, string[]> };

describe('ERP filter fields', () => {
  it('mirror the backend openapi metadata for every entity', () => {
    expect(Object.keys(metadata.filter_fields).length).toBeGreaterThan(100);
    for (const [entity, fields] of Object.entries(metadata.filter_fields)) {
      expect(filterFieldsFor(entity), entity).toEqual(fields);
    }
  });

  it('answers per entity, case-insensitively, with the platform default otherwise', () => {
    expect(isFilterable('Ticket', 'priority')).toBe(true);
    expect(isFilterable('Ticket', 'subject')).toBe(false);
    expect(isFilterable('NoSuchEntity', 'status')).toBe(true);
  });
});

describe('per-suite field metadata', () => {
  it('matches what build-erp-fields.mjs generates, one owning suite per entity', async () => {
    const { buildErpFieldFiles, splitBySuite } =
      await import('../../../../scripts/generators/build-erp-fields.mjs');
    const full = JSON.parse(
      readFileSync(
        new URL('../../../../backend/docs/openapi-metadata.json', import.meta.url),
        'utf8',
      ),
    ) as { entity_suites: Record<string, string> };
    const files = await buildErpFieldFiles(full);
    for (const [name, content] of Object.entries(files)) {
      expect(readFileSync(new URL(`./fields/${name}`, import.meta.url), 'utf8'), name).toBe(
        content,
      );
    }
    const split = splitBySuite(full);
    for (const [suite, { filter, sort }] of Object.entries(split)) {
      for (const entity of [...Object.keys(filter), ...Object.keys(sort)]) {
        const owner =
          full.entity_suites[entity] === 'crmops' ? 'crm-ops' : full.entity_suites[entity];
        expect(owner, entity).toBe(suite);
      }
    }
  });
});
