import { RBAC_RESOURCE_ALIASES } from '@linearbits/sdk';
import { CUSTOM_FIELD_PREFIX } from '@erp-platform/api/customFields';
import '@erp/platform/rbacAliases';
import type { ErpEntityField, ErpEntitySurface } from './entity';

/** Field names by record type, as the server lists them (`{ product: ['cost_price'] }`). */
export type RoleFields = Readonly<Record<string, readonly string[]>>;

function fieldsOf(fields: RoleFields | undefined, entity: string): readonly string[] {
  const key = entity.toLowerCase();
  return fields?.[RBAC_RESOURCE_ALIASES[key] ?? key] ?? [];
}

/** A rule on `custom_fields` is on every one of the company's own fields. */
const names = (rules: readonly string[], field: string): boolean =>
  rules.includes(field) ||
  (field.startsWith(CUSTOM_FIELD_PREFIX) && rules.includes(CUSTOM_FIELD_PREFIX.slice(0, -1)));

/** Whether the viewer's roles keep `field` of `entity` from them. */
export function isFieldHidden(
  hidden: RoleFields | undefined,
  entity: string,
  field: string,
): boolean {
  return names(fieldsOf(hidden, entity), field);
}

/**
 * The surface as the viewer's roles show it: without the fields they hide, and
 * with the ones they keep from being changed out of the form. The server does
 * the same to every read and save.
 */
export function surfaceForRole(
  surface: ErpEntitySurface,
  hidden: RoleFields | undefined,
  readOnly: RoleFields | undefined,
): ErpEntitySurface {
  const gone = fieldsOf(hidden, surface.entity);
  const locked = fieldsOf(readOnly, surface.entity);
  if (gone.length === 0 && locked.length === 0) return surface;
  const fields = surface.fields.flatMap((field): ErpEntityField[] => {
    if (names(gone, field.key)) return [];
    return [names(locked, field.key) ? { ...field, readOnly: true } : field];
  });
  return { ...surface, fields };
}
