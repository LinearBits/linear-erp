import { describe, expect, it } from 'vitest';
import { parseRuleGuide, unlistedField } from '../lib/ruleFields';
import {
  answerDay,
  answerMode,
  changeAnswer,
  changeOp,
  dayAnswer,
  dayParts,
  daysMissing,
  dayValue,
  likeFields,
} from './cellEdit';

const WORDS = parseRuleGuide({
  reads: [
    {
      name: '',
      label: 'The sales order',
      fields: [
        { name: 'total', label: 'Total', kind: 'number' },
        { name: 'deposit', label: 'Deposit', kind: 'number' },
        { name: 'due_date', label: 'Due date', kind: 'date' },
        { name: 'customer_id', label: 'Customer', kind: 'record', record: 'Customer' },
        { name: 'lines', label: 'Lines', kind: 'data' },
      ],
    },
    {
      name: 'customer',
      label: 'Customer',
      fields: [
        { name: 'credit_limit', label: 'Credit limit', kind: 'number' },
        { name: 'since', label: 'Customer since', kind: 'datetime' },
        { name: 'price_list_id', label: 'Price list', kind: 'record', record: 'PriceList' },
      ],
    },
  ],
  answers: [{ name: 'set.due_date', label: 'Due date', kind: 'date' }],
});
const field = (path: string) => WORDS.readByPath.get(path) ?? unlistedField(path);
const DUE = WORDS.answerByPath.get('set.due_date')!;

describe('changing how a condition compares', () => {
  it('keeps the value where the new comparison can use it', () => {
    expect(changeOp({ op: '>=', value: '100' }, '<')).toEqual({ op: '<', value: '100' });
    expect(changeOp({ op: '>=', value: '100' }, 'between')).toEqual({
      op: 'between',
      value: '100..',
    });
    expect(changeOp({ op: 'between', value: '100..200' }, '>')).toEqual({ op: '>', value: '100' });
    expect(changeOp({ op: '==', value: 'gold' }, 'in')).toEqual({ op: 'in', value: 'gold' });
    expect(changeOp({ op: 'in', value: 'gold, silver' }, '!=')).toEqual({
      op: '!=',
      value: 'gold',
    });
    expect(changeOp({ op: 'in', value: 'gold, silver' }, 'not_in').value).toBe('gold, silver');
    expect(changeOp({ op: 'before', value: 'today-30' }, 'after').value).toBe('today-30');
  });

  it('drops a value the new comparison cannot use', () => {
    expect(changeOp({ op: '==', value: 'gold' }, 'before').value).toBe('');
    expect(changeOp({ op: 'before', value: 'today' }, 'filled')).toEqual({
      op: 'filled',
      value: '',
    });
    expect(changeOp({ op: '==', value: 'gold' }, 'between').value).toBe('');
    expect(changeOp({ op: '>', value: '=customer.credit_limit' }, '>').value).toBe('');
  });

  it('compares with a field once one is asked for, and keeps the one already chosen', () => {
    expect(changeOp({ op: '>', value: '5' }, '>', true)).toEqual({ op: '>', value: '=' });
    expect(changeOp({ op: '>', value: '=deposit' }, '<', true).value).toBe('=deposit');
  });

  it('starts an expression from what the cell said, and gives it back', () => {
    const asked = changeOp({ op: 'between', value: '1..5' }, 'expr');
    expect(asked).toEqual({ op: 'expr', value: '>= 1 and <= 5' });
    expect(changeOp(asked, 'between')).toEqual({ op: 'between', value: '1..5' });
    expect(changeOp({ op: 'expr', value: 'len($) > 3' }, '==')).toEqual({ op: '==', value: '' });
    expect(changeOp({ op: '==', value: '' }, 'expr')).toEqual({ op: 'expr', value: '' });
  });
});

describe('the fields a cell can be compared with', () => {
  const names = (path: string) =>
    likeFields(WORDS, field(path)).flatMap((g) => g.fields.map((f) => f.path));

  it('offers fields that hold the same, never the field itself', () => {
    expect(names('total')).toEqual(['deposit', 'customer.credit_limit']);
    expect(names('due_date')).toEqual(['customer.since']);
    expect(names('customer_id')).toEqual([]);
  });

  it('offers every single value for a field nobody described', () => {
    expect(names('request.note')).not.toContain('lines');
    expect(names('request.note')).toContain('total');
  });
});

describe('days', () => {
  it('reads and writes a date, today and days around it', () => {
    for (const value of ['', '2026-01-31', 'today', 'today-30', 'today+7', 'today-']) {
      expect(dayValue(dayParts(value))).toBe(value);
    }
    expect(dayParts('today-')).toEqual({ mode: 'ago', date: '', days: '' });
    expect(dayValue({ mode: 'ahead', date: '', days: '7 days' })).toBe('today+7');
  });

  it('writes an answer the engine makes a date of, and reads it back', () => {
    const inAWeek = dayAnswer({ mode: 'ahead', date: '', days: '7' });
    expect(inAWeek).toBe('=d(now.date).add(7, "d").format("%Y-%m-%d")');
    expect(answerDay(inAWeek)).toEqual({ mode: 'ahead', date: '', days: '7' });
    expect(answerDay(dayAnswer({ mode: 'today', date: '', days: '' }))?.mode).toBe('today');
    expect(answerDay('2026-01-31')).toEqual({ mode: 'date', date: '2026-01-31', days: '' });
    expect(answerDay('=due_date')).toBeNull();
  });

  it('knows when the number of days is missing', () => {
    expect(daysMissing(dayAnswer({ mode: 'ago', date: '', days: '' }))).toBe(true);
    expect(daysMissing(dayAnswer({ mode: 'ago', date: '', days: '3' }))).toBe(false);
    expect(daysMissing('2026-01-31')).toBe(false);
  });
});

describe('how an answer says what it holds', () => {
  const plain = unlistedField('set.note');

  it('tells a value, a field, a day and a formula apart', () => {
    expect(answerMode('', plain, WORDS)).toBe('value');
    expect(answerMode('high', plain, WORDS)).toBe('value');
    expect(answerMode('=', plain, WORDS)).toBe('field');
    expect(answerMode('=customer.credit_limit', plain, WORDS)).toBe('field');
    expect(answerMode('=customer.unknown', plain, WORDS)).toBe('formula');
    expect(answerMode('=total * 2', plain, WORDS)).toBe('formula');
    expect(answerMode('', DUE, WORDS)).toBe('date');
    expect(answerMode('=now.date', DUE, WORDS)).toBe('today');
    expect(answerMode('2026-01-31', DUE, WORDS)).toBe('date');
    expect(answerMode('=due_date', DUE, WORDS)).toBe('field');
  });

  it('starts a formula from what the cell held, and any other way afresh', () => {
    expect(changeAnswer('high', 'formula')).toBe('="high"');
    expect(changeAnswer('=total', 'formula')).toBe('=total');
    expect(changeAnswer('=total', 'value')).toBe('');
    expect(changeAnswer('high', 'field')).toBe('=');
    expect(changeAnswer('', 'today')).toBe('=now.date');
    expect(daysMissing(changeAnswer('', 'ahead'))).toBe(true);
  });
});
