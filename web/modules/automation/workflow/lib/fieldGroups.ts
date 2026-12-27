import type { EntityRecord } from '@linearbits/sdk';
import {
  CUSTOM_FIELD_PREFIX,
  gatherCustomFields,
  spreadCustomFields,
} from '@erp-platform/api/customFields';

/**
 * Some fields stand inside a value when they are stored: those a company made
 * itself in the `custom_fields` of a record, and a fact such as `customer.tier`
 * inside the customer a rule is told about. People choose and set each by its
 * whole name.
 */

/** Which of them a step takes: only the company's own fields of a record, or a group of any name. */
export type FieldGroups = 'custom' | 'any';

type Values = Readonly<Record<string, unknown>>;

/** Where a record keeps the fields its company made. */
export const CUSTOM_GROUP = CUSTOM_FIELD_PREFIX.slice(0, -1);

const isGroup = (value: unknown): value is Values =>
  typeof value === 'object' && value !== null && !Array.isArray(value);

/** `{ customer: { tier } }` → `{ 'customer.tier' }`. */
export function spreadGroups(values: Values, groups: FieldGroups | undefined): Values {
  if (!groups) return values;
  if (groups === 'custom') return spreadCustomFields(values as EntityRecord);
  const out: Record<string, unknown> = {};
  const add = (inside: Values, prefix: string) => {
    for (const [key, value] of Object.entries(inside)) {
      if (isGroup(value) && Object.keys(value).length > 0) add(value, `${prefix}${key}.`);
      else out[prefix + key] = value;
    }
  };
  add(values, '');
  return out;
}

/**
 * The other way round, as a step stores them. A name stays whole while
 * something else is set where its group would stand, so neither is lost.
 */
export function gatherGroups(values: Values, groups: FieldGroups | undefined): Values {
  if (!groups) return values;
  const isTaken = (group: string) => Object.hasOwn(values, group) && !isGroup(values[group]);
  if (groups === 'custom') return isTaken(CUSTOM_GROUP) ? values : gatherCustomFields(values);
  const out: Record<string, unknown> = {};
  for (const [name, value] of Object.entries(values)) {
    const path = name.split('.');
    const outer = path.slice(0, -1);
    const whole =
      !path.every(Boolean) || outer.some((_, i) => isTaken(path.slice(0, i + 1).join('.')));
    let inside = out;
    for (const group of whole ? [] : outer) {
      const before = inside[group];
      const next = isGroup(before) ? { ...before } : {};
      inside[group] = next;
      inside = next;
    }
    const key = whole ? name : path.at(-1)!;
    const placed = inside[key];
    inside[key] = isGroup(value) && isGroup(placed) ? { ...placed, ...value } : value;
  }
  return out;
}
