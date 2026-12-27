// @vitest-environment happy-dom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { ANSWER_ALLOWED, vocabulary, type RuleField } from '../lib/ruleFields';
import { AnswerCell } from './AnswerCell';
import { ConditionCell } from './ConditionCell';
import type { DecisionCellCondition } from './conditions';

const STATUS: RuleField = {
  path: 'status',
  label: 'Status',
  kind: 'text',
  options: [
    { value: 'draft', label: 'Draft' },
    { value: 'confirmed', label: 'Confirmed' },
  ],
};
const TOTAL: RuleField = { path: 'total', label: 'Total', kind: 'number' };
const PAID: RuleField = { path: 'is_paid', label: 'Paid', kind: 'yes_no' };

const WORDS = vocabulary(
  [
    {
      name: '',
      label: 'Sales order',
      fields: [
        TOTAL,
        STATUS,
        PAID,
        { path: 'due_date', label: 'Due date', kind: 'date' },
        { path: 'note', label: 'Note', kind: 'text' },
      ],
    },
    {
      name: 'customer',
      label: 'Customer',
      fields: [{ path: 'customer.credit_limit', label: 'Credit limit', kind: 'number' }],
    },
  ],
  [],
  { hook: true },
);
const ROLES = [
  { value: 'manager', label: 'Manager' },
  { value: 'cashier', label: 'Cashier' },
];

const field = (path: string, kind: RuleField['kind']): RuleField => ({ path, label: 'Fee', kind });

function answer(of: RuleField, start = '') {
  const seen = { value: start };
  const Host = () => {
    const [value, setValue] = useState(start);
    seen.value = value;
    return (
      <AnswerCell
        name="Fee"
        marks={{}}
        field={of}
        words={WORDS}
        roles={ROLES}
        value={value}
        onChange={setValue}
      />
    );
  };
  render(<Host />);
  return seen;
}

function condition(of: RuleField, start: DecisionCellCondition = { op: 'any', value: '' }) {
  const seen = { cell: start };
  const Host = () => {
    const [cell, setCell] = useState(start);
    seen.cell = cell;
    return (
      <ConditionCell
        name="Asked"
        marks={{}}
        field={of}
        words={WORDS}
        roles={ROLES}
        cell={cell}
        onChange={setCell}
      />
    );
  };
  render(<Host />);
  return seen;
}

const change = (name: string, value: string) =>
  fireEvent.change(screen.getByLabelText(name), { target: { value } });
const offered = (name: string) =>
  [...screen.getByLabelText<HTMLSelectElement>(name).options].map((option) => option.textContent);

afterEach(cleanup);

describe('what a row answers', () => {
  it('takes a number, the same as another field, or a formula of its own', () => {
    const seen = answer(field('set.fee', 'number'));
    expect(offered('Fee: how')).toEqual(['This number', 'Same as another field', 'Own formula']);
    change('Fee', '12.5');
    expect(seen.value).toBe('12.5');

    change('Fee: how', 'field');
    // Only what holds a number as well is offered.
    expect(offered('Fee')).toEqual(['Choose a field…', 'Total', 'Credit limit']);
    change('Fee', 'customer.credit_limit');
    expect(seen.value).toBe('=customer.credit_limit');

    change('Fee: how', 'formula');
    expect(screen.getByLabelText<HTMLInputElement>('Fee').value).toBe('customer.credit_limit');
    // While it is typed, a formula can be the name of a field: it stays a formula.
    change('Fee', 'total');
    expect(screen.getByLabelText<HTMLSelectElement>('Fee: how').value).toBe('formula');
    change('Fee', 'total * 0.1');
    expect(seen.value).toBe('=total * 0.1');
  });

  it('counts days from today without a formula to be typed', () => {
    const seen = answer(field('set.promised_date', 'date'));
    change('Fee: how', 'ahead');
    change('Fee: number of days', '14');
    expect(seen.value).toBe('=d(now.date).add(14, "d").format("%Y-%m-%d")');
    expect(screen.getByLabelText<HTMLInputElement>('Fee: number of days').value).toBe('14');
    change('Fee: how', 'today');
    expect(seen.value).toBe('=now.date');
    expect(screen.queryByLabelText('Fee')).toBeNull();
    change('Fee: how', 'date');
    change('Fee', '2027-01-31');
    expect(seen.value).toBe('2027-01-31');
  });

  it('allows, refuses or says nothing in the decision of a rule', () => {
    const seen = answer({ path: ANSWER_ALLOWED, label: 'Allowed', kind: 'yes_no' });
    expect(offered('Fee')).toEqual(['Says nothing', 'Allow it', 'Refuse it', 'Own formula']);
    change('Fee', 'false');
    expect(seen.value).toBe('false');
    change('Fee', 'formula');
    change('Fee: formula', 'total < 100');
    expect(seen.value).toBe('=total < 100');
  });

  it('answers yes, no, or what another field says', () => {
    const seen = answer(field('set.is_rush', 'yes_no'));
    expect(offered('Fee')).toEqual([
      'Nothing',
      'Yes',
      'No',
      'Same as another field',
      'Own formula',
    ]);
    change('Fee', 'field');
    change('Fee: field', 'is_paid');
    expect(seen.value).toBe('=is_paid');
    change('Fee', '');
    expect(seen.value).toBe('');
  });

  it('offers the choices of a field, and keeps a stored one it does not know', () => {
    const seen = answer({ ...STATUS, path: 'set.status' }, 'on_hold');
    expect(offered('Fee')).toEqual(['on_hold', 'Draft', 'Confirmed']);
    change('Fee', 'draft');
    expect(seen.value).toBe('draft');
  });
});

describe('what a row asks', () => {
  it('asks for a number between two', () => {
    const seen = condition(TOTAL, { op: '>', value: '100' });
    change('Asked operator', 'between');
    change('Asked value: to', '500');
    expect(seen.cell).toEqual({ op: 'between', value: '100..500' });
    change('Asked value: from', '');
    change('Asked value: to', '');
    expect(seen.cell.value).toBe('');
  });

  it('asks for one of several choices, each of which can be taken out again', () => {
    const seen = condition(STATUS);
    change('Asked operator', 'in');
    change('Asked value: add', 'draft');
    change('Asked value: add', 'confirmed');
    expect(seen.cell).toEqual({ op: 'in', value: 'draft, confirmed' });
    expect(screen.queryByLabelText('Asked value: add')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Asked value: take out Draft' }));
    expect(seen.cell.value).toBe('confirmed');
  });

  it('asks for one of several texts typed one after the other', () => {
    const seen = condition(field('note', 'text'));
    change('Asked operator', 'in');
    change('Asked value', 'gift, urgent');
    expect(seen.cell).toEqual({ op: 'in', value: 'gift, urgent' });
  });

  it('finds a text in a longer one as it is typed', () => {
    const seen = condition(field('note', 'text'));
    change('Asked operator', 'contains');
    change('Asked value', 'gift');
    expect(seen.cell).toEqual({ op: 'contains', value: 'gift' });
  });

  it('starts an expression from what the cell said, and gives it back', () => {
    const seen = condition(TOTAL, { op: '>', value: '1000' });
    change('Asked operator', 'expr');
    expect(seen.cell).toEqual({ op: 'expr', value: '> 1000' });
    change('Asked value', '>= 2000');
    change('Asked operator', '>=');
    expect(seen.cell).toEqual({ op: '>=', value: '2000' });
  });

  it('offers yes and no in words', () => {
    const seen = condition(PAID);
    expect(offered('Asked operator').slice(0, 3)).toEqual(['can be anything', 'is Yes', 'is No']);
    change('Asked operator', 'yes');
    expect(seen.cell).toEqual({ op: '==', value: 'true' });
    expect(screen.queryByLabelText('Asked value')).toBeNull();
  });
});
