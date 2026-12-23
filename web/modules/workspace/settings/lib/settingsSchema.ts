/**
 * Typed module settings: `system_settings` rows of one category, read with
 * `getModuleSettings` and written with `saveModuleSettings`. Each schema
 * mirrors the Go validator that owns the category (salessettings,
 * reportsettings, workflowsettings, hrsettings, taxsettings, collectionsettings,
 * bookingsettings, membershipsettings, inventorysettings),
 * so the form offers exactly the keys, options and bounds the server accepts,
 * and a key never saved shows the server's default. The schemas themselves
 * live in `commerceSettings.ts` and `backOfficeSettings.ts`.
 */

import {
  HR_SETTINGS,
  PAYROLL_SETTINGS,
  REPORTS_SETTINGS,
  WORKFLOW_SETTINGS,
} from './backOfficeSettings';
import {
  BOOKINGS_SETTINGS,
  COLLECTIONS_SETTINGS,
  MEMBERSHIPS_SETTINGS,
  SALES_SETTINGS,
  TAX_SETTINGS,
} from './commerceSettings';
import type { ModuleSettingsSchema, SettingField, SettingValue } from './settingsSchemaTypes';

export { RECEIVING_SETTINGS } from './commerceSettings';
export type { ModuleSettingsSchema, SettingField, SettingValue };

export const MODULE_SETTINGS: readonly ModuleSettingsSchema[] = [
  SALES_SETTINGS,
  TAX_SETTINGS,
  COLLECTIONS_SETTINGS,
  HR_SETTINGS,
  PAYROLL_SETTINGS,
  REPORTS_SETTINGS,
  WORKFLOW_SETTINGS,
  BOOKINGS_SETTINGS,
  MEMBERSHIPS_SETTINGS,
];

export function findModuleSettings(category: string): ModuleSettingsSchema | undefined {
  const code = category.trim().toLowerCase();
  return MODULE_SETTINGS.find((s) => s.category === code);
}

export function schemaFields(schema: ModuleSettingsSchema): SettingField[] {
  return schema.sections.flatMap((s) => [...s.fields]);
}

/**
 * A stored `setting_value` as a plain value: jsonb comes back decoded, the
 * page's own saves as JSON text (`"\"net_30\""`, `"30"`, `"true"`), and some
 * rows as bare text (`net_30`). Mirrors salessettings.DecodeValue.
 */
export function decodeSettingValue(raw: unknown): unknown {
  if (typeof raw !== 'string') return raw;
  let decoded: unknown;
  try {
    decoded = JSON.parse(raw);
  } catch {
    return raw.trim();
  }
  if (typeof decoded === 'string') {
    try {
      const inner: unknown = JSON.parse(decoded);
      if (typeof inner === 'string') return inner;
    } catch {
      // A plain string.
    }
  }
  return decoded;
}

const TIME_RE = /^([01]\d|2[0-3]):[0-5]\d$/;

/** A decoded value as the field's type, or null when the server would not use it. */
export function coerceSettingValue(field: SettingField, raw: unknown): SettingValue | null {
  const value = decodeSettingValue(raw);
  switch (field.type) {
    case 'boolean':
      if (typeof value === 'boolean') return value;
      return value === 'true' ? true : value === 'false' ? false : null;
    case 'integer':
    case 'number': {
      const n = typeof value === 'number' ? value : typeof value === 'string' ? Number(value) : NaN;
      if (!Number.isFinite(n) || n < field.min || n > field.max) return null;
      return field.type === 'integer' && !Number.isInteger(n) ? null : n;
    }
    case 'select': {
      const match = field.options.find((o) => String(o.value) === String(value));
      return match ? match.value : null;
    }
    case 'time': {
      const text = typeof value === 'string' ? value.trim() : '';
      return text === '' || TIME_RE.test(text) ? text : null;
    }
    case 'text':
    case 'longtext':
    case 'warehouse':
    case 'income-account':
      return typeof value === 'string'
        ? value.trim()
        : typeof value === 'number'
          ? String(value)
          : null;
  }
}

/** The company's values by key; a key never saved (or saved unreadably) holds its default. */
export function currentSettingValues(
  schema: ModuleSettingsSchema,
  rows: readonly Readonly<Record<string, unknown>>[],
): Record<string, SettingValue> {
  const stored = new Map<string, unknown>();
  for (const row of rows) {
    const key = row['setting_key'];
    if (typeof key === 'string') stored.set(key.trim(), row['setting_value']);
  }
  const values: Record<string, SettingValue> = {};
  for (const field of schemaFields(schema)) {
    values[field.key] =
      (stored.has(field.key) ? coerceSettingValue(field, stored.get(field.key)) : null) ??
      field.defaultValue;
  }
  return values;
}

/** Keys whose value differs from the server's default. */
export function customizedKeys(
  schema: ModuleSettingsSchema,
  values: Readonly<Record<string, SettingValue>>,
): string[] {
  return schemaFields(schema)
    .filter((f) => values[f.key] !== undefined && values[f.key] !== f.defaultValue)
    .map((f) => f.key);
}

/** The form control's value: a boolean for switches, text for everything else. */
export function settingInputValue(field: SettingField, value: SettingValue): string | boolean {
  if (field.type === 'boolean') return value === true;
  return String(value);
}

/** Form input → the value to save, or an error sentence. */
export function parseSettingInput(
  field: SettingField,
  input: string | boolean,
): { readonly value: SettingValue } | { readonly error: string } {
  if (field.type === 'boolean') return { value: input === true };
  const text = typeof input === 'string' ? input.trim() : '';
  switch (field.type) {
    case 'integer':
    case 'number': {
      const n = Number(text);
      if (text === '' || !Number.isFinite(n)) return { error: `${field.label}: enter a number.` };
      if (field.type === 'integer' && !Number.isInteger(n))
        return { error: `${field.label}: enter a whole number.` };
      if (n < field.min || n > field.max)
        return { error: `${field.label}: enter ${field.min} to ${field.max}.` };
      return { value: n };
    }
    case 'select': {
      const match = field.options.find((o) => String(o.value) === text);
      return match ? { value: match.value } : { error: `${field.label}: choose an option.` };
    }
    case 'time':
      return text === '' || TIME_RE.test(text)
        ? { value: text }
        : { error: `${field.label}: use a time like 09:00.` };
    case 'text':
      if (field.required && text === '') return { error: `${field.label}: required.` };
      if (text.length > field.maxLength)
        return { error: `${field.label}: at most ${field.maxLength} characters.` };
      if (text !== '' && field.pattern && !field.pattern.test(text))
        return { error: `${field.label}: ${field.patternHint ?? 'not allowed'}.` };
      return { value: text };
    case 'longtext':
      return [...text].length > field.maxLength
        ? { error: `${field.label}: at most ${field.maxLength} characters.` }
        : { value: text };
    case 'warehouse':
    case 'income-account':
      return { value: text };
  }
}

export interface SettingWrite {
  readonly key: string;
  readonly value: string;
  readonly data_type: 'boolean' | 'number' | 'string';
}

/** `saveModuleSettings` values for the keys that changed, as JSON text. */
export function changedSettingValues(
  schema: ModuleSettingsSchema,
  saved: Readonly<Record<string, SettingValue>>,
  next: Readonly<Record<string, SettingValue>>,
): SettingWrite[] {
  const out: SettingWrite[] = [];
  for (const field of schemaFields(schema)) {
    const value = next[field.key];
    if (value === undefined || value === saved[field.key]) continue;
    out.push({
      key: field.key,
      value: JSON.stringify(value),
      data_type:
        typeof value === 'boolean' ? 'boolean' : typeof value === 'number' ? 'number' : 'string',
    });
  }
  return out;
}

/** A value as a reader would say it: "Net 30", "On", "30 days". */
export function describeSetting(field: SettingField, value: SettingValue): string {
  switch (field.type) {
    case 'boolean':
      return value === true ? 'On' : 'Off';
    case 'select':
      return field.options.find((o) => o.value === value)?.label ?? String(value);
    case 'integer':
    case 'number':
      if (value === 0 && field.zeroLabel) return field.zeroLabel;
      return field.unit ? `${value} ${field.unit}` : String(value);
    case 'warehouse':
      return value === '' ? 'Company default' : 'A chosen warehouse';
    case 'income-account':
      return value === '' ? 'None' : 'A chosen account';
    case 'time':
      return value === '' ? 'Off' : String(value);
    default:
      return value === '' ? 'None' : String(value);
  }
}
