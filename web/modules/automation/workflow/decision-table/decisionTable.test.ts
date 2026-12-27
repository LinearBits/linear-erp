import { describe, expect, it } from 'vitest';
import { cellText, cellValue, isExactNumber, listText, splitList } from './cells';
import { gridToJdm } from './jdm';
import { parseDecisionTableDoc } from './model';
import { DECISION_TABLE_STARTERS } from './starters';

describe('a table in the short form', () => {
  it('reads conditions, answers and formulas as the grid shows them', () => {
    const doc = parseDecisionTableDoc({
      hit_policy: 'collect',
      inputs: ['code', { field: 'tags' }],
      outputs: ['label', 'rate'],
      rules: [
        {
          description: 'Text that looks like a number',
          when: { code: { '==': '15' }, tags: { in: ['a,b', 7, ''] } },
          then: { label: '', rate: 7 },
        },
        { when: { code: 15, tags: { contains: ' x ' } }, then: { label: 'true' } },
        { when: { code: { expr: '> limit' } }, then: { rate: { expr: ' amount * 2' } } },
      ],
    });
    expect(doc.hitPolicy).toBe('collect');
    expect(doc.inputs).toEqual(['code', 'tags']);
    expect(doc.rules.map((rule) => [rule.when, rule.then])).toEqual([
      [
        { code: { op: '==', value: '"15"' }, tags: { op: 'in', value: '"a,b", 7, ""' } },
        { label: '""', rate: '7' },
      ],
      [
        { code: { op: '==', value: '15' }, tags: { op: 'contains', value: '" x "' } },
        { label: '"true"', rate: '' },
      ],
      [
        { code: { op: 'expr', value: '> limit' }, tags: { op: 'any', value: '' } },
        { label: '', rate: '= amount * 2' },
      ],
    ]);
    expect(parseDecisionTableDoc({ hit_policy: 'unique' }).hitPolicy).toBe('first');
  });
});

describe('the examples', () => {
  it('can all be stored as they are', () => {
    for (const starter of DECISION_TABLE_STARTERS) {
      expect(() => gridToJdm(starter.doc, starter.name), starter.id).not.toThrow();
    }
  });
});

describe('the text of a value cell', () => {
  it('reads a number, true, false and null as such and anything else as text', () => {
    expect(cellValue(' 15 ')).toBe(15);
    expect(cellValue('-2.50')).toBe(-2.5);
    expect(cellValue('true')).toBe(true);
    expect(cellValue('null')).toBeNull();
    expect(cellValue('gold')).toBe('gold');
    expect(cellValue('"15"')).toBe('15');
    expect(cellValue('""')).toBe('');
    expect(cellValue('"')).toBe('"');
    expect(cellValue('1e3')).toBe('1e3');
  });

  it('writes a value as the text that reads back as it', () => {
    for (const value of [
      'gold',
      '15',
      '',
      ' a ',
      'true',
      'null',
      '"x"',
      '"',
      'a"',
      15,
      false,
      null,
    ]) {
      expect(cellValue(cellText(value)), JSON.stringify(value)).toBe(value);
    }
    expect(cellText('gold')).toBe('gold');
    expect(cellText('15')).toBe('"15"');
    expect(cellText('')).toBe('""');
    expect(cellText({ a: 1 })).toBe('{"a":1}');
  });

  it('splits a list at the commas outside quotes', () => {
    expect(splitList('us, ca ,, "a, b", "", 3')).toEqual(['us', 'ca', '"a, b"', '""', '3']);
    expect(splitList(' , ')).toEqual([]);
    expect(splitList('"a" b, c')).toEqual(['"a" b', 'c']);
    expect(listText(['a,b', 7, '', 'us'])).toBe('"a,b", 7, "", us');
  });

  it('counts a number’s digits without the zeros in front', () => {
    for (const number of [
      '0',
      '-0.5',
      '123456789012345',
      '000123456789012345',
      '12345.6789012345',
    ]) {
      expect(isExactNumber(number), number).toBe(true);
    }
    for (const number of ['1234567890123456', '-1234567890123456', '0.1234567890123456']) {
      expect(isExactNumber(number), number).toBe(false);
    }
  });

  it('keeps text that starts with = apart from a formula', () => {
    expect(cellText('=SUM')).toBe('"=SUM"');
    expect(cellValue('"=SUM"')).toBe('=SUM');
  });
});
