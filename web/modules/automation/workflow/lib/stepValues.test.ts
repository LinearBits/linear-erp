import { describe, expect, it } from 'vitest';
import {
  isAlwaysThere,
  isValueSet,
  pathText,
  readOptionalValue,
  readStepValue,
  stepOutputs,
  stepReference,
  typedNumber,
  valueWords,
  writeStepValue,
  type StepValue,
} from './stepValues';

describe('stepValues', () => {
  it('writes every kind of value as text it reads back', () => {
    const values: StepValue[] = [
      { from: 'fixed', value: 'open' },
      { from: 'fixed', value: 12.5 },
      { from: 'fixed', value: false },
      { from: 'field', field: 'customer.tier' },
      { from: 'step', step: 'find-1', path: 'record.total' },
      { from: 'step', step: 'read-1', path: 'data.order number' },
      { from: 'today', days: 0 },
      { from: 'today', days: -7 },
      { from: 'now' },
      { from: 'template', text: 'Order {{entity.name}}' },
    ];
    for (const value of values) expect(readStepValue(writeStepValue(value))).toEqual(value);
    expect(writeStepValue({ from: 'nothing' })).toBeNull();
    expect(readStepValue(['a'])).toBeNull();
  });

  it('puts a name with spaces in brackets, which is how an expression reads it', () => {
    expect(pathText('data.order number')).toBe('data["order number"]');
    expect(stepReference('{{ node[\'read-1\'].outputs.data["order number"] }}')).toEqual({
      step: 'read-1',
      path: 'data.order number',
    });
    expect(stepReference('{{node["a"].outputs}}')).toEqual({ step: 'a', path: '' });
    expect(stepReference('{{entity.total}}')).toBeNull();
  });

  it('reads a field that may be absent as nothing, and reads that back as the same field', () => {
    expect(pathText('custom_fields.region', true)).toBe('custom_fields.?region');
    expect(pathText('data.order number', true)).toBe('data[?"order number"]');
    expect(stepOutputs('find-1', 'record.tier', true)).toBe(
      '{{node["find-1"].outputs.record.?tier}}',
    );
    expect(stepOutputs('find-1')).toBe('{{node["find-1"].outputs}}');
    expect(readOptionalValue('{{entity.custom_fields.?region}}')).toEqual({
      from: 'field',
      field: 'custom_fields.region',
    });
    expect(readOptionalValue('{{node["read-1"].outputs.data[?"order number"]}}')).toEqual({
      from: 'step',
      step: 'read-1',
      path: 'data.order number',
    });
    // Only a field is read that way: other text stays as somebody wrote it.
    expect(readOptionalValue('Really.?no')).toEqual({ from: 'fixed', value: 'Really.?no' });
    expect(readOptionalValue(12)).toEqual({ from: 'fixed', value: 12 });
  });

  it('knows which values are never empty in a run', () => {
    expect(isAlwaysThere({ from: 'fixed', value: '' })).toBe(true);
    expect(isAlwaysThere({ from: 'today', days: 3 })).toBe(true);
    expect(isAlwaysThere({ from: 'field', field: 'due_at' })).toBe(false);
    expect(isAlwaysThere({ from: 'step', step: 'a', path: 'b' })).toBe(false);
  });

  it('knows a value that says something from one that is still open', () => {
    const open: StepValue[] = [
      { from: 'fixed', value: ' ' },
      { from: 'fixed', value: Number.NaN },
      { from: 'field', field: '' },
      { from: 'step', step: '', path: 'record.id' },
      { from: 'step', step: 'find-1', path: '' },
      { from: 'template', text: ' ' },
    ];
    for (const value of [undefined, ...open])
      expect(isValueSet(value), JSON.stringify(value)).toBe(false);
    const set: StepValue[] = [
      { from: 'fixed', value: 0 },
      { from: 'fixed', value: false },
      { from: 'field', field: 'total' },
      { from: 'step', step: 'find-1', path: 'record.id' },
      { from: 'today', days: 0 },
      { from: 'nothing' },
      { from: 'template', text: '{{entity.total}}' },
    ];
    for (const value of set) expect(isValueSet(value), JSON.stringify(value)).toBe(true);
  });

  it('takes a number while it is typed, and no other text', () => {
    expect(typedNumber('12.')).toBe(12);
    expect(typedNumber(' -.5 ')).toBe(-0.5);
    for (const text of ['', '-', '1e3', '12,5', '0x10']) expect(typedNumber(text)).toBeNull();
  });

  it('says a value in words', () => {
    const label = (field: string) => (field === 'due_at' ? 'Due date' : field);
    expect(valueWords({ from: 'field', field: 'due_at' }, label)).toBe('Due date');
    expect(valueWords({ from: 'fixed', value: 'partially_paid' })).toBe('Partially paid');
    expect(valueWords({ from: 'fixed', value: 'Riyadh, north' })).toBe('Riyadh, north');
    expect(valueWords({ from: 'today', days: -1 })).toBe('1 day ago');
    expect(valueWords({ from: 'today', days: 1 })).toBe('1 day from today');
    expect(valueWords({ from: 'today', days: 14 })).toBe('14 days from today');
    expect(valueWords({ from: 'field', field: '' })).toBe('…');
    expect(isValueSet({ from: 'fixed', value: ' ' })).toBe(false);
    expect(isValueSet({ from: 'fixed', value: 0 })).toBe(true);
  });
});
