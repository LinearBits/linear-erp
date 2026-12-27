import { existsSync, globSync, readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import {
  coerceFormValue,
  FieldValueError,
  type ErpEntityField,
  type ErpEntitySurface,
} from '@erp/kit/entity';
import { applyTemplateValues, initialDraft } from '@erp/kit/formDraft';
import { resolveRecordValues, resolveStarterValues } from '@erp/kit/recordTemplates';
import { rowsFromValue, rowsSpec, visibleRowFields } from '@erp/kit/rows';
import { ERP_ALL_MODULES } from '@erp/shell/moduleRegistry';

const schemas = (
  JSON.parse(
    readFileSync(new URL('../../backend/docs/entity-schemas.json', import.meta.url), 'utf8'),
  ) as { schemas: Record<string, { properties?: Record<string, unknown> }> }
).schemas;

const SURFACES = await Promise.all(
  ERP_ALL_MODULES.flatMap((module) =>
    (module.entities ?? []).map(async (surface) => ({
      name: `${module.id}/${surface.id}`,
      surface,
      presets: [...(surface.presets ?? []), ...((await surface.loadPresets?.()) ?? [])],
      starters: [
        ...(surface.starterTemplates ?? []),
        ...((await surface.loadStarterTemplates?.()) ?? []),
      ],
    })),
  ),
);
/** Days that catch a preset which only works in some months: month ends, a leap day, year ends. */
const DAYS = ['2026-01-31', '2026-06-15', '2026-12-31', '2028-02-29'];

function schemaKeys(entity: string): ReadonlySet<string> {
  const key = `Entity_${entity.charAt(0).toUpperCase()}${entity.slice(1).toLowerCase()}`;
  return new Set(Object.keys(schemas[key]?.properties ?? {}));
}

function formFields(surface: ErpEntitySurface): readonly ErpEntityField[] {
  return surface.fields.filter((field) => field.form !== false && !field.readOnly);
}

function isDay(text: string): boolean {
  const day = /^\d{4}-\d{2}-\d{2}$/.test(text) ? new Date(`${text}T00:00:00Z`) : null;
  return day !== null && !Number.isNaN(day.getTime()) && day.toISOString().startsWith(text);
}

/** Why `value` cannot be what `field` holds, or null when it can. */
function problemWith(field: ErpEntityField, value: unknown): string | null {
  if (value === null || value === undefined || value === '') return 'is empty: leave the key out';
  const text = typeof value === 'object' ? JSON.stringify(value) : String(value);
  if (/(^|\{\{\s*)@/.test(text)) return `keeps an unknown moving value: ${text}`;
  const spec = rowsSpec(field);
  if (spec) {
    if (!Array.isArray(value)) return 'is not a list of rows';
    const known = new Set(spec.fields.map((sub) => sub.key));
    for (const row of rowsFromValue(field, value)) {
      const extra = Object.keys(row).find((key) => !known.has(key));
      if (extra) return `has a row with an unknown key: ${extra}`;
      for (const sub of visibleRowFields(spec, row)) {
        const cell = row[sub.key];
        if (cell === undefined || cell === null || cell === '') continue;
        const problem = problemWith(sub, cell);
        if (problem) return `has a row where ${sub.key} ${problem}`;
      }
    }
    return null;
  }
  if (field.options && field.options.length > 0) {
    return field.options.some((o) => o.value === text && o.selectable !== false)
      ? null
      : `is not a choice: ${text}`;
  }
  switch (field.type) {
    case 'boolean':
      return typeof value === 'boolean' ? null : `is not true or false: ${text}`;
    case 'number':
    case 'money':
    case 'percent':
      return Number.isFinite(Number(text)) ? null : `is not a number: ${text}`;
    case 'integer':
      return Number.isInteger(Number(text)) ? null : `is not a whole number: ${text}`;
    case 'date':
      return isDay(text) ? null : `is not a day: ${text}`;
    case 'datetime':
      return Number.isNaN(new Date(text).getTime()) ? `is not a time: ${text}` : null;
    case 'ref':
      return field.refValueField ? null : 'points at a record that may not exist';
    default:
      return typeof value === 'string' ? null : `is not text: ${text}`;
  }
}

/** Pairs of start and end fields whose order the server checks. */
const PERIODS: readonly (readonly [string, string])[] = [
  ['start_date', 'end_date'],
  ['starts_on', 'ends_on'],
  ['starts_at', 'ends_at'],
  ['valid_from', 'valid_to'],
  ['effective_from', 'effective_to'],
  ['period_start', 'period_end'],
  ['review_period_start', 'review_period_end'],
  ['shift_start', 'shift_end'],
  ['appointment_start', 'appointment_end'],
  ['clock_in', 'clock_out'],
  ['sales_start', 'sales_end'],
  ['joined_at', 'expires_at'],
  ['next_date', 'end_date'],
  ['issued_on', 'expires_on'],
  ['posted_date', 'closing_date'],
  ['enrolled_at', 'due_date'],
];

function backwards(values: Readonly<Record<string, unknown>>): string | null {
  for (const [from, to] of PERIODS) {
    const [a, b] = [values[from], values[to]];
    if (typeof a === 'string' && typeof b === 'string' && a > b) return `${to} is before ${from}`;
  }
  return null;
}

function repeats(ids: readonly string[]): readonly string[] {
  return ids.filter((id, i) => ids.indexOf(id) !== i);
}

describe('presets of every create form', () => {
  const withPresets = SURFACES.filter(({ presets }) => presets.length > 0);

  it.each(withPresets.map((s) => [s.name, s] as const))(
    '%s names fields its form has, with values they hold',
    (_, { surface, presets }) => {
      const fields = new Map(formFields(surface).map((field) => [field.key, field]));
      const problems: string[] = [];
      for (const preset of presets) {
        for (const day of DAYS) {
          const values = resolveRecordValues(preset.values, day);
          const order = backwards(values);
          if (order) problems.push(`${preset.id} on ${day}: ${order}`);
          for (const [key, value] of Object.entries(values)) {
            const field = fields.get(key);
            const problem = field ? problemWith(field, value) : 'is not on the form';
            if (problem) problems.push(`${preset.id} on ${day}: ${key} ${problem}`);
          }
        }
      }
      expect(problems).toEqual([]);
      expect(repeats(presets.map((p) => p.id))).toEqual([]);
      expect(repeats(presets.map((p) => p.label))).toEqual([]);
    },
  );

  it.each(withPresets.map((s) => [s.name, s] as const))(
    '%s fills its form with every value of a preset',
    (_, { surface, presets }) => {
      const fields = formFields(surface);
      const initial = initialDraft(fields, null, null);
      for (const preset of presets) {
        const values = resolveRecordValues(preset.values, '2026-06-15');
        const { draft } = applyTemplateValues({
          fields,
          initial,
          base: initial,
          draft: initial,
          values,
        });
        for (const field of fields) {
          if (!(field.key in values) || rowsSpec(field)) continue;
          const sent = coerceFormValue(field, draft[field.key] ?? '');
          const expected = values[field.key];
          const instant = field.type === 'datetime' ? new Date(String(expected)).toISOString() : '';
          expect(String(sent), `${preset.id}: ${field.key}`).toBe(
            instant || String(expected).trim(),
          );
        }
      }
    },
  );
});

describe('starters of every setup list', () => {
  const withStarters = SURFACES.filter(({ starters }) => starters.length > 0);

  it.each(withStarters.map((s) => [s.name, s] as const))(
    '%s sends records the server can take',
    (_, { surface, starters }) => {
      const fields = new Map(surface.fields.map((field) => [field.key, field]));
      const known = schemaKeys(surface.entity);
      const problems: string[] = [];
      for (const item of starters) {
        const match = item.matchField ?? surface.titleField;
        if (match && !item.payload[match])
          problems.push(`${item.id}: no ${match} to recognize it by`);
        for (const field of formFields(surface)) {
          const set = item.payload[field.key] ?? field.defaultValue ?? field.defaultFrom;
          if (field.required && set === undefined)
            problems.push(`${item.id}: ${field.key} is missing`);
        }
        for (const day of DAYS) {
          const values = resolveStarterValues(surface, item, day);
          const order = backwards(values);
          if (order) problems.push(`${item.id} on ${day}: ${order}`);
          for (const [key, value] of Object.entries(values)) {
            const field = fields.get(key);
            // A starter is a whole record, so it may say that a text is empty.
            if (value === '') continue;
            if (field) {
              const problem = problemWith(field, value);
              if (problem) problems.push(`${item.id} on ${day}: ${key} ${problem}`);
            } else if (!known.has(key)) {
              problems.push(`${item.id}: ${key} is not a field of ${surface.entity}`);
            }
          }
        }
      }
      expect(problems).toEqual([]);
      expect(repeats(starters.map((s) => s.id))).toEqual([]);
      const names = starters.map((s) =>
        String(s.payload[s.matchField ?? surface.titleField ?? 'name'] ?? '').toLowerCase(),
      );
      expect(repeats(names)).toEqual([]);
    },
  );
});

describe('examples and choices on every form', () => {
  it('keeps defaults and suggestions to values the field can hold', () => {
    const problems: string[] = [];
    for (const { name, surface } of SURFACES) {
      for (const field of formFields(surface)) {
        for (const option of field.suggestions ?? []) {
          const problem = problemWith(field, option.value);
          if (problem) problems.push(`${name}.${field.key} suggestion ${problem}`);
        }
        if (field.placeholder?.trim().toLowerCase() === field.label.toLowerCase())
          problems.push(`${name}.${field.key} repeats its label as the example`);
        if (field.defaultValue !== undefined && !rowsSpec(field)) {
          try {
            coerceFormValue(field, String(field.defaultValue));
          } catch (err) {
            if (!(err instanceof FieldValueError)) throw err;
            problems.push(`${name}.${field.key} default: ${err.message}`);
          }
        }
      }
    }
    expect(problems).toEqual([]);
  });
});

/** The module files a page of the ERP loads before anything is opened. */
function shellFiles(): ReadonlySet<string> {
  const root = dirname(fileURLToPath(import.meta.url));
  const seen = new Set<string>();
  const next = globSync('*/*/module.ts', { cwd: root }).map((file) => resolve(root, file));
  for (let file = next.pop(); file; file = next.pop()) {
    if (seen.has(file)) continue;
    seen.add(file);
    const source = readFileSync(file, 'utf8');
    for (const [, spec = ''] of source.matchAll(
      /^(?:import|export)(?! type)[^;]*?from '(\.[^']+)';/gm,
    )) {
      const base = resolve(dirname(file), spec);
      const hit = [`${base}.ts`, `${base}.tsx`, `${base}/index.ts`].find((path) =>
        existsSync(path),
      );
      if (hit) next.push(hit);
    }
  }
  return seen;
}

describe('long lists of templates', () => {
  it('load with the form that shows them, not with the shell', () => {
    const files = [...shellFiles()];
    expect(files.length).toBeGreaterThan(50);
    expect(
      files.filter((file) => /(Presets|Starters|starter\w*Templates)\.ts$/.test(file)),
    ).toEqual([]);
  });
});
