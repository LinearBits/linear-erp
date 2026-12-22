import { RBAC_RESOURCE_ALIASES } from '@linearbits/sdk';
import '@erp/platform/rbacAliases';
import type { ErpEntityField, ErpEntitySurface } from './entity';

/** Field names by record type, as the server lists them (`{ product: ['cost_price'] }`). */
export type RoleFields = Readonly<Record<string, readonly string[]>>;

function fieldsOf(fields: RoleFields | undefined, entity: string): readonly string[] {
  const key = entity.toLowerCase();
  return fields?.[RBAC_RESOURCE_ALIASES[key] ?? key] ?? [];
}

/** Whether the viewer's roles keep `field` of `entity` from them. */
export function isFieldHidden(
  hidden: RoleFields | undefined,
  entity: string,
  field: string,
): boolean {
  return fieldsOf(hidden, entity).includes(field);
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
    if (gone.includes(field.key)) return [];
    return [locked.includes(field.key) ? { ...field, readOnly: true } : field];
  });
  return { ...surface, fields };
}
