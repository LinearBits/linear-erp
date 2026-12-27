import { describe, expect, it } from 'vitest';
import { objectText, readValueLines, writeValueLines } from './objectValues';

describe('objectValues', () => {
  const stored = {
    status: 'open',
    total: 12.5,
    customer_id: '{{entity.customer_id}}',
    due_date: null,
    notes: '',
    lines: [{ product_id: 'p1' }],
  };

  it('reads an object as fields with values, and writes the same object back', () => {
    const lines = readValueLines(stored);
    expect(lines?.map(({ field, value }) => [field, value?.from])).toEqual([
      ['status', 'fixed'],
      ['total', 'fixed'],
      ['customer_id', 'field'],
      ['due_date', 'nothing'],
      ['notes', undefined],
      ['lines', undefined],
    ]);
    expect(writeValueLines(lines ?? [])).toEqual(stored);
    expect(
      writeValueLines([
        { field: 'customer_id', value: { from: 'field', field: '' } },
        { field: 'due_date', value: { from: 'today', days: Number.NaN } },
      ]),
    ).toEqual({ customer_id: '', due_date: '' });
  });

  it('reads an object that was written as text, templates included', () => {
    expect(readValueLines('{"assigned_to": "{{user.id}}"}')).toEqual([
      { field: 'assigned_to', value: { from: 'template', text: '{{user.id}}' } },
    ]);
    expect(readValueLines('  ')).toEqual([]);
    expect(readValueLines(undefined)).toEqual([]);
  });

  it('lists what stands in a group by its whole name, and shows it as text the way it is stored', () => {
    const grouped = { status: 'open', custom_fields: { region: 'Giza' } };
    const lines = readValueLines(grouped, 'custom');
    expect(lines?.map(({ field }) => field)).toEqual(['status', 'custom_fields.region']);
    expect(readValueLines(JSON.stringify(grouped), 'custom')).toEqual(lines);
    expect(readValueLines(grouped)?.map(({ field }) => field)).toEqual(['status', 'custom_fields']);
    expect(JSON.parse(objectText(writeValueLines(lines ?? []), 'custom'))).toEqual(grouped);
  });

  it('leaves what is no object of fields as text', () => {
    expect(readValueLines('{{node["a"].outputs.record}}')).toBeNull();
    expect(readValueLines('{"status":')).toBeNull();
    expect(readValueLines('[1, 2]')).toBeNull();
    expect(objectText({ a: 1 })).toBe('{\n  "a": 1\n}');
    expect(objectText('{"a":')).toBe('{"a":');
    expect(objectText(undefined)).toBe('');
    expect(objectText(null)).toBe('');
  });
});
