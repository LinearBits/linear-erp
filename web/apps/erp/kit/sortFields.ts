import { isCustomFieldKey } from '@erp-platform/api/customFields';
import { SORT_FIELDS } from './fieldMetadata';

/**
 * Columns each ERP entity may be sorted by, from `backend/erp/docs/openapi-metadata.json`
 * (`sort_fields`), split by suite into `fields/*.generated.ts`. Entities absent
 * there use the platform default below, which build-erp-fields.mjs mirrors.
 */
const DEFAULT_SORT_FIELDS: readonly string[] = ['id', 'name', 'created_at', 'updated_at'];

export function sortFieldsFor(entity: string): readonly string[] {
  return SORT_FIELDS[entity.toLowerCase()] ?? DEFAULT_SORT_FIELDS;
}

/** `field` or `-field`, when the server will order by it. */
export function isSortable(entity: string, sort: string): boolean {
  const field = sort.replace(/^-/, '');
  return isCustomFieldKey(field) || sortFieldsFor(entity).includes(field);
}
