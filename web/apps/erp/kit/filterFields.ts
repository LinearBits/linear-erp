import { isCustomFieldKey } from '@erp-platform/api/customFields';
import { FILTER_FIELDS } from './fieldMetadata';

/**
 * Keys each ERP entity's list may filter on by equality, from
 * `backend/erp/docs/openapi-metadata.json` (`filter_fields`), split by suite
 * into `fields/*.generated.ts`. Any other key makes `POST /entities/<E>/filter`
 * answer 400. Entities absent there use the platform default below, which
 * scripts/generators/build-erp-fields.mjs mirrors.
 */
const DEFAULT_FILTER_FIELDS: readonly string[] = [
  'id',
  'tenant_id',
  'company_id',
  'status',
  'created_at',
  'updated_at',
  'deleted_at',
  'archived',
  'name',
  'number',
];

export function filterFieldsFor(entity: string): readonly string[] {
  return FILTER_FIELDS[entity.toLowerCase()] ?? DEFAULT_FILTER_FIELDS;
}

/** Whether the server accepts an equality filter on `field` for `entity`. */
export function isFilterable(entity: string, field: string): boolean {
  return isCustomFieldKey(field) || filterFieldsFor(entity).includes(field);
}
