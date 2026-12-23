import { describe, expect, it } from 'vitest';
import type { ErpCustomField } from '@erp-platform/api/customFields';
import {
  customChoiceOf,
  customFieldsOf,
  isTypedFilter,
  isTypedFilterValue,
  rangeFilter,
  serverFilters,
  typedFilterLabel,
  withCustomFields,
} from './customFields';
import {
  coerceFormValue,
  formatFieldValue,
  inputValueOf,
  tableFields,
  type ErpEntitySurface,
} from './entity';

const field = (over: Partial<ErpCustomField>): ErpCustomField => ({
  id: over.key ?? 'f',
  company_id: 'c1',
  entity: 'Customer',
  key: 'area',
  label: 'Delivery area',
  type: 'text',
  options: [],
  help: '',
  required: false,
  in_list: false,
  position: 1,
  retired: false,
  ...over,
});

const OWN = [
  field({ help: 'Where we deliver', required: true, in_list: true }),
  field({ key: 'floor', label: 'Floor', type: 'number' }),
  field({ key: 'since', label: 'Since', type: 'date' }),
  field({ key: 'wholesale', label: 'Wholesale', type: 'yes_no' }),
  field({ key: 'route', label: 'Route', type: 'choice', options: ['East', 'West'] }),
  field({ key: 'old', label: 'Old', retired: true }),
  field({ key: 'shelf', label: 'Shelf', entity: 'Product' }),
];

const surface = {
  id: 'customers',
  entity: 'Customer',
  title: 'Customers',
  noun: 'Customer',
  resource: 'customers',
  fields: [
    { key: 'name', label: 'Name', type: 'text' },
    { key: 'city', label: 'City', type: 'text' },
  ],
} as unknown as ErpEntitySurface;

const ctx = { refLabels: new Map<string, string>(), fallbackCurrency: undefined };

describe('a company’s own fields on the standard screens', () => {
  it('come after the record’s own ones, in use only, and only the chosen ones as columns', () => {
    const merged = withCustomFields(surface, OWN);
    expect(merged.fields.map((f) => f.key)).toEqual([
      'name',
      'city',
      'custom_fields.area',
      'custom_fields.floor',
      'custom_fields.since',
      'custom_fields.wholesale',
      'custom_fields.route',
    ]);
    expect(tableFields(merged).map((f) => f.key)).toEqual(['name', 'city', 'custom_fields.area']);
    expect(merged.fields[2]).toMatchObject({ required: true, hint: 'Where we deliver' });
    expect(withCustomFields(surface, [])).toBe(surface);
    expect(withCustomFields(surface, undefined)).toBe(surface);
  });

  it('keeps “no” apart from “not answered”', () => {
    const [wholesale] = customFieldsOf([OWN[3]!], 'Customer');
    const key = 'custom_fields.wholesale';
    expect(inputValueOf(wholesale!, false)).toBe('false');
    expect(inputValueOf(wholesale!, undefined)).toBe('');
    expect(coerceFormValue(wholesale!, '')).toBeNull();
    expect(coerceFormValue(wholesale!, 'true')).toBe('true');
    expect(formatFieldValue(wholesale!, { [key]: false }, ctx)).toBe('No');
    expect(formatFieldValue(wholesale!, { [key]: true }, ctx)).toBe('Yes');
  });

  it('finds the choice a spreadsheet cell names', () => {
    const [, , , wholesale, route] = customFieldsOf(OWN, 'Customer');
    expect(customChoiceOf(route!, ' west ')).toBe('West');
    expect(customChoiceOf(route!, 'North')).toBeUndefined();
    expect(customChoiceOf(wholesale!, 'TRUE')).toBe('true');
    expect(customChoiceOf(wholesale!, 'no')).toBe('false');
  });
});

describe('their filters', () => {
  const fields = customFieldsOf(OWN, 'Customer');
  const [area, floor, since, wholesale] = fields;

  it('ask the server for a text it contains and a range', () => {
    expect(
      serverFilters(
        {
          status: 'active',
          'custom_fields.area': 'nor',
          'custom_fields.floor': rangeFilter('2', '5'),
          'custom_fields.since': rangeFilter('2026-01-01', ''),
          'custom_fields.route': 'East',
        },
        fields,
      ),
    ).toEqual({
      status: 'active',
      'custom_fields.area': { $contains: 'nor' },
      'custom_fields.floor': { $gte: 2, $lte: 5 },
      'custom_fields.since': { $gte: '2026-01-01' },
      'custom_fields.route': 'East',
    });
    const plain = { status: 'active' };
    expect(serverFilters(plain, fields)).toBe(plain);
  });

  it('are typed only for texts, numbers and dates, and refuse what is neither', () => {
    expect(fields.map(isTypedFilter)).toEqual([true, true, true, false, false]);
    expect(isTypedFilter({ key: 'city', label: 'City', type: 'text' })).toBe(false);
    expect(isTypedFilterValue(area!, ' ')).toBe(false);
    expect(isTypedFilterValue(floor!, '2..')).toBe(true);
    expect(isTypedFilterValue(floor!, 'x..5')).toBe(false);
    expect(isTypedFilterValue(floor!, '..')).toBe(false);
    expect(isTypedFilterValue(since!, '2026-01-01..2026-02-01')).toBe(true);
    expect(isTypedFilterValue(since!, 'soon')).toBe(false);
    expect(isTypedFilter(wholesale!)).toBe(false);
  });

  it('read as words', () => {
    expect(typedFilterLabel(area!, 'nor')).toBe('nor');
    expect(typedFilterLabel(floor!, '2..5')).toBe('2 to 5');
    expect(typedFilterLabel(floor!, '..5')).toBe('up to 5');
    expect(typedFilterLabel(floor!, '2..')).toBe('from 2');
    expect(typedFilterLabel(floor!, '2..2')).toBe('2');
  });
});
