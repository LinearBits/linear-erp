import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { isSortable, sortFieldsFor } from './sortFields';

const metadata = JSON.parse(
  readFileSync(new URL('../../../../backend/docs/openapi-metadata.json', import.meta.url), 'utf8'),
) as { sort_fields: Record<string, string[]> };

describe('ERP sort fields', () => {
  it('mirror the backend openapi metadata for every entity', () => {
    for (const [entity, fields] of Object.entries(metadata.sort_fields)) {
      expect(sortFieldsFor(entity), entity).toEqual(fields);
    }
  });

  it('accepts ascending and descending sorts the server allows', () => {
    expect(isSortable('Customer', '-full_name')).toBe(true);
    expect(isSortable('Customer', 'phone')).toBe(false);
    expect(isSortable('NoSuchEntity', 'created_at')).toBe(true);
  });
});
