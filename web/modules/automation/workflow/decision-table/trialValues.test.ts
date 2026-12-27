import { describe, expect, it } from 'vitest';
import type { RuleField } from '../lib/ruleFields';
import { flatValues, requestValues, typedSample } from './trialValues';

const field = (path: string, kind: RuleField['kind']): RuleField => ({ path, label: path, kind });
const fields = [
  field('total', 'number'),
  field('zip', 'text'),
  field('rush', 'yes_no'),
  field('custom_fields.size', 'text'),
  field('custom_fields.color', 'text'),
  field('changed_fields', 'list'),
  field('lines', 'data'),
  field('extra', 'any'),
];

describe('what a rule is tried with', () => {
  it('sends each field as what it holds, and nothing for an empty one', () => {
    expect(
      requestValues(fields, {
        total: '1200.50',
        zip: '"0815"',
        rush: 'false',
        'custom_fields.size': 'L',
        'custom_fields.color': '"red"',
        changed_fields: 'total, status',
        lines: '[{"sku":"A"}]',
        extra: '15',
      }),
    ).toEqual({
      total: 1200.5,
      zip: '0815',
      rush: false,
      custom_fields: { size: 'L', color: 'red' },
      changed_fields: ['total', 'status'],
      lines: [{ sku: 'A' }],
      extra: 15,
    });
    expect(requestValues(fields, { total: ' ', zip: '' })).toEqual({});
  });

  it('names the field that is not what it has to be', () => {
    expect(() => requestValues(fields, { total: 'many' })).toThrow('total has to be a number');
    expect(() => requestValues(fields, { lines: '[{' })).toThrow('lines is not written as JSON');
  });

  it('fills the form from a sample and reads it back as the same values', () => {
    const sample = { total: 5, zip: '0815', rush: true, custom_fields: { size: 'L' }, lines: [1] };
    const typed = typedSample(fields, sample);
    expect(typed['zip']).toBe('"0815"');
    expect(requestValues(fields, typed)).toEqual(sample);
  });

  it('names nested values by their whole name', () => {
    expect(flatValues({ a: 1, b: { c: 'x', d: { e: true } }, f: [1], g: {} })).toEqual([
      ['a', 1],
      ['b.c', 'x'],
      ['b.d.e', true],
      ['f', [1]],
      ['g', {}],
    ]);
  });
});
