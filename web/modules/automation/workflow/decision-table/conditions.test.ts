import { describe, expect, it } from 'vitest';
import {
  conditionProblem,
  conditionSource,
  dayFromToday,
  daysFromToday,
  rangeEnds,
  readCondition,
  type DecisionCellCondition,
} from './conditions';

/**
 * Each condition with the test of the rule engine it is stored as. The engine
 * was asked what these forms answer for an empty field: "is not", "does not
 * contain" and "includes none of" hold, the others do not.
 */
const STORED: readonly (readonly [DecisionCellCondition, string])[] = [
  [{ op: 'any', value: '' }, ''],
  [{ op: '>=', value: '100' }, '>= 100'],
  [{ op: '>', value: '=customer.credit_limit' }, '> customer.credit_limit'],
  [{ op: '==', value: '=customer.tier' }, '== customer.tier'],
  [{ op: 'between', value: '1.5..5' }, '>= 1.5 and <= 5'],
  [{ op: 'between', value: '-5..-1' }, '>= -5 and <= -1'],
  [{ op: 'in', value: 'gold, "a, b", 3' }, 'in ["gold", "a, b", 3]'],
  [{ op: 'not_in', value: 'gold, silver' }, 'not in ["gold", "silver"]'],
  [{ op: 'contains', value: 'PRO' }, 'contains($, "PRO")'],
  [{ op: 'not_contains', value: 'PRO' }, 'not contains($ ?? "", "PRO")'],
  [{ op: 'starts', value: 'PRO' }, 'startsWith($, "PRO")'],
  [{ op: 'has_any', value: 'manager, owner' }, 'some($ ?? [], # in ["manager", "owner"])'],
  [{ op: 'has_none', value: 'manager' }, 'none($ ?? [], # in ["manager"])'],
  [{ op: 'empty', value: '' }, 'in ["", null]'],
  [{ op: 'filled', value: '' }, 'not in ["", null]'],
  [{ op: 'before', value: '2026-02-01' }, 'd($).isBefore("2026-02-01", "day")'],
  [{ op: 'on_or_before', value: 'today' }, 'd($).isSameOrBefore(now.date, "day")'],
  [{ op: 'on', value: 'today' }, 'd($).isSame(now.date, "day")'],
  [
    { op: 'not_on', value: '2026-02-01' },
    '$ not in ["", null] and not d($).isSame("2026-02-01", "day")',
  ],
  [{ op: 'before', value: 'today-30' }, 'd($).isBefore(d(now.date).sub(30, "d"), "day")'],
  [{ op: 'on_or_after', value: 'today+7' }, 'd($).isSameOrAfter(d(now.date).add(7, "d"), "day")'],
  [{ op: 'after', value: '=due_date' }, 'd($).isAfter(d(due_date), "day")'],
];

describe('a condition as the rule engine reads it', () => {
  it.each(STORED)('%j is stored as %s and read back', (cell, source) => {
    expect(conditionSource(cell)).toBe(source);
    expect(readCondition(source)).toEqual(cell);
  });

  it('reads the other ways to write the same test', () => {
    expect(readCondition('[1..5]')).toEqual({ op: 'between', value: '1..5' });
    expect(readCondition('>=1 and <=5')).toEqual({ op: 'between', value: '1..5' });
    expect(readCondition('< cart_total')).toEqual({ op: '<', value: '=cart_total' });
    expect(readCondition('"wholesale"')).toEqual({ op: '==', value: 'wholesale' });
    expect(readCondition('true')).toEqual({ op: '==', value: 'true' });
    expect(readCondition('some($, # in ["a"])')).toEqual({ op: 'has_any', value: 'a' });
    expect(readCondition('d($).isSame(d(now.date), "day")')).toEqual({ op: 'on', value: 'today' });
    expect(readCondition('in ["", "x"]')).toEqual({ op: 'in', value: '"", x' });
  });

  it('leaves a test that means something else to the expression', () => {
    for (const source of [
      // An empty list answers no here, and yes in the form the grid writes.
      'none($, # in ["a"])',
      'not contains($, "a")',
      '> 10 and < 20',
      'd($).isBefore("soon", "day")',
      '$ not in ["", null] and not d($).isAfter("2026-02-01", "day")',
      '== customer.tier or == "gold"',
      'd($).isSame(d(total * 2), "day")',
    ]) {
      expect(readCondition(source), source).toBeNull();
    }
  });

  it('says what is missing or cannot be', () => {
    const problem = (op: DecisionCellCondition['op'], value: string) =>
      conditionProblem({ op, value });
    expect(problem('>=', '')).toContain('add a value to compare with');
    expect(problem('in', ' , ')).toContain('choose at least one value');
    expect(problem('has_any', '')).toContain('choose at least one value');
    expect(problem('between', '1..')).toBe('type both numbers, the smaller one first.');
    expect(problem('between', '9..1')).toContain('nothing is between 9 and 1');
    expect(problem('before', 'soon')).toBe('choose a date.');
    expect(problem('>', '=')).toBe('choose the field to compare with.');
    expect(problem('>', '=total * 2')).toContain('is not the name of a field');
    expect(problem('empty', '')).toBeNull();
    expect(problem('filled', '')).toBeNull();
  });
});

describe('the parts of a value', () => {
  it('counts days from today both ways', () => {
    for (const value of ['today', 'today-30', 'today+7']) {
      expect(dayFromToday(daysFromToday(value)!)).toBe(value);
    }
    expect(daysFromToday('2026-01-31')).toBeNull();
  });

  it('takes a range apart, also while it is being typed', () => {
    expect(rangeEnds('1..5')).toEqual(['1', '5']);
    expect(rangeEnds('1.5..3')).toEqual(['1.5', '3']);
    expect(rangeEnds('..5')).toEqual(['', '5']);
    expect(rangeEnds('7')).toEqual(['7', '']);
  });
});
