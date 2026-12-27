import { describe, expect, it } from 'vitest';
import type { DecisionCellCondition } from '../decision-table/conditions';
import { readTests, testSource, testsSource } from './branchTests';

const cell = (op: DecisionCellCondition['op'], value = ''): DecisionCellCondition => ({
  op,
  value,
});

describe('the tests of a branch', () => {
  it.each([
    ['total', cell('>=', '1000'), 'total >= 1000'],
    ['customer.tier', cell('==', 'gold'), 'customer.tier == "gold"'],
    ['price', cell('==', 'US$'), 'price == "US$"'],
    ['total', cell('>', '=customer.credit_limit'), 'total > customer.credit_limit'],
    ['total', cell('between', '10..20'), 'total >= 10 and total <= 20'],
    ['tier', cell('in', 'gold, silver'), 'tier in ["gold", "silver"]'],
    ['tier', cell('not_in', 'gold'), 'tier not in ["gold"]'],
    ['note', cell('contains', 'a $ sign'), 'contains(note, "a $ sign")'],
    ['note', cell('not_contains', 'x'), 'not contains(note ?? "", "x")'],
    ['due', cell('before', 'today-30'), 'd(due).isBefore(d(now.date).sub(30, "d"), "day")'],
    [
      'due',
      cell('not_on', '2026-01-31'),
      'due not in ["", null] and not d(due).isSame("2026-01-31", "day")',
    ],
    ['user.roles', cell('has_any', 'manager'), 'some(user.roles ?? [], # in ["manager"])'],
    ['paid', cell('!=', 'true'), 'paid != true'],
    ['note', cell('empty'), 'note in ["", null]'],
  ])('writes and reads what is asked of %s', (field, asked, source) => {
    expect(testSource({ field, cell: asked })).toBe(source);
    expect(readTests(source)).toEqual([{ field, cell: asked }]);
  });

  it('reads several tests, and an "and" inside a text is part of the text', () => {
    const source = 'total > 5 and name == "salt and pepper" and total >= 1 and total <= 9';
    const tests = readTests(source);
    expect(tests?.map((test) => test.field)).toEqual(['total', 'name', 'total']);
    expect(tests && testsSource(tests)).toBe(source);
  });

  it('leaves what it would not write back to the expression', () => {
    expect(readTests('total > 5 or vip == true')).toBeNull();
    expect(readTests('total * 2 > 5')).toBeNull();
    expect(readTests('total > limit * 0.8')).toBeNull();
    expect(readTests('len(items) > 3')).toBeNull();
    expect(readTests('')).toBeNull();
  });

  it('reads another spacing or another quotation mark as the same', () => {
    expect(readTests("tier=='gold'  and total>=10")).toEqual([
      { field: 'tier', cell: cell('==', 'gold') },
      { field: 'total', cell: cell('>=', '10') },
    ]);
  });

  it('says what a test still needs', () => {
    expect(() => testSource({ field: '', cell: cell('==', 'x') })).toThrow('choose the field');
    expect(() => testSource({ field: 'total', cell: cell('any') })).toThrow(
      'choose what must be so',
    );
    expect(() => testSource({ field: 'total', cell: cell('>', '') })).toThrow('add a value');
  });
});
