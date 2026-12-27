// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { EMPTY_VOCABULARY, vocabulary } from '../lib/ruleFields';
import { FieldChooserSheet, nameProblem } from './FieldChooserSheet';

const FIELDS = [
  {
    name: '',
    label: 'Sales order',
    fields: [
      { path: 'total', label: 'Total', kind: 'number' as const },
      {
        path: 'note',
        label: 'Note',
        kind: 'text' as const,
        description: 'What the customer asked',
      },
    ],
  },
  {
    name: 'customer',
    label: 'Customer',
    fields: [{ path: 'customer.credit_limit', label: 'Credit limit', kind: 'number' as const }],
  },
];

function choose(props: Partial<Parameters<typeof FieldChooserSheet>[0]> = {}) {
  const onChoose = vi.fn();
  const onClose = vi.fn();
  render(
    <FieldChooserSheet
      open
      side="input"
      words={vocabulary(FIELDS, [], { hook: true })}
      used={['total']}
      onChoose={onChoose}
      onClose={onClose}
      {...props}
    />,
  );
  return { onChoose, onClose };
}

const search = (query: string) =>
  fireEvent.change(screen.getByLabelText('Find a field'), { target: { value: query } });
const nameBox = () => screen.getByLabelText(/^Name of a field that is not listed/);

afterEach(cleanup);

describe('choosing the field of a column', () => {
  it('finds one by its label or its group, and says what it holds', () => {
    const { onChoose } = choose();
    search('credit');
    expect(screen.queryByRole('region', { name: 'Sales order' })).toBeNull();
    const customer = screen.getByRole('region', { name: 'Customer' });
    expect(customer.textContent).toContain('Number');
    fireEvent.click(within(customer).getByRole('button', { name: /^Credit limit/ }));
    expect(onChoose).toHaveBeenCalledWith('customer.credit_limit');
  });

  it('says that nothing fits a search, with the way back', () => {
    choose();
    search('colour');
    expect(screen.queryByRole('region')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(screen.getByRole('region', { name: 'Customer' })).toBeTruthy();
  });

  it('lists a field that is a column already, without choosing it twice', () => {
    choose();
    const total = screen.getByRole<HTMLButtonElement>('button', { name: /^Total/ });
    expect(total.disabled).toBe(true);
    expect(total.textContent).toContain('In the table');
  });

  it('takes no name typed by hand where every field is known', () => {
    choose();
    expect(screen.queryByText('Name of a field that is not listed')).toBeNull();
  });

  it('takes a name typed by hand where a workflow sends more than is listed', () => {
    const { onChoose } = choose({ words: EMPTY_VOCABULARY, used: ['amount'] });
    fireEvent.change(nameBox(), { target: { value: 'amount' } });
    expect(screen.getByText('amount is a column already.')).toBeTruthy();
    fireEvent.keyDown(nameBox(), { key: 'Enter' });
    expect(onChoose).not.toHaveBeenCalled();
    fireEvent.change(nameBox(), { target: { value: ' order total ' } });
    fireEvent.keyDown(nameBox(), { key: 'Enter' });
    expect(onChoose).toHaveBeenCalledWith('order_total');
  });
});

describe('a name typed by hand', () => {
  it('is one the rules can read', () => {
    expect(nameProblem('order_total', [])).toBeNull();
    expect(nameProblem('', [])).toBeNull();
    expect(nameProblem('in', [])).toMatch(/^in has a meaning of its own/);
    expect(nameProblem('1st', [])).toMatch(/^Use letters, digits and underscores/);
  });
});
