/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpEntityField, ErpEntitySurface } from '@erp/kit/entity';
import { EntityForm } from './EntityForm';
import { FieldValue } from './FieldValue';

afterEach(cleanup);

const tiers: ErpEntityField = {
  key: 'tiers',
  label: 'Spend tiers',
  type: 'json',
  hint: 'A basket gets the highest tier it reaches.',
  rows: {
    noun: 'tier',
    empty: 'No spend tiers yet.',
    fields: [
      { key: 'min_amount', label: 'Spend from', type: 'number', required: true },
      { key: 'percentage', label: 'Percent off', type: 'percent', required: true },
    ],
    check: (row) => (Number(row['percentage']) > 100 ? 'At most 100% off.' : null),
  },
};

const surface = {
  id: 'promos',
  entity: 'Promotion',
  title: 'Promotions',
  noun: 'Promotion',
  resource: 'promotions',
  fields: [{ key: 'name', label: 'Name', type: 'text' }, tiers],
} as ErpEntitySurface;

function renderForm(record: Record<string, unknown> | null) {
  const onSubmit = vi.fn();
  const onDirtyChange = vi.fn();
  const view = render(
    <EntityForm
      surface={surface}
      record={record}
      formId="f"
      onSubmit={onSubmit}
      onDirtyChange={onDirtyChange}
    />,
  );
  const submit = () => fireEvent.submit(view.container.querySelector('form')!);
  return { ...view, onSubmit, onDirtyChange, submit };
}

const rowsOf = () => screen.getAllByRole('group', { name: /^Tier \d$/ });
const valuesOf = () =>
  rowsOf().map((row) =>
    within(row)
      .getAllByRole('spinbutton')
      .map((input) => (input as HTMLInputElement).value),
  );
const type = (input: HTMLElement, value: string) => fireEvent.change(input, { target: { value } });

describe('RowsField in an entity form', () => {
  it('shows an empty state and adds a row that takes focus', () => {
    renderForm(null);
    const fieldset = screen.getByRole('group', { name: 'Spend tiers' });
    expect(within(fieldset).getByText('No spend tiers yet.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Add tier' }));
    expect(rowsOf()).toHaveLength(1);
    expect(document.activeElement).toBe(within(rowsOf()[0]!).getAllByRole('spinbutton')[0]);
  });

  it('restores an empty row collection and focuses the next available control', () => {
    const { submit, onSubmit } = renderForm({ name: 'Spring', tiers: [] });
    fireEvent.click(screen.getByRole('button', { name: 'Add tier' }));
    fireEvent.click(screen.getByRole('button', { name: 'Reset Spend tiers' }));
    expect(screen.getByText('No spend tiers yet.')).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Add tier' }));
    submit();
    expect(onSubmit).toHaveBeenCalledWith({});
  });

  it('loads stored rows, sends nothing for an untouched list, and sends only the rows when edited', () => {
    const { onSubmit, onDirtyChange, submit } = renderForm({
      id: 'p1',
      name: 'Spring',
      tiers: [
        { min_amount: 100, percentage: 5 },
        { min_amount: 250, percentage: 10 },
      ],
    });
    expect(valuesOf()).toEqual([
      ['100', '5'],
      ['250', '10'],
    ]);
    submit();
    expect(onSubmit).toHaveBeenLastCalledWith({});
    type(within(rowsOf()[1]!).getByRole('spinbutton', { name: 'Percent off' }), '12');
    expect(onDirtyChange).toHaveBeenLastCalledWith(true);
    submit();
    expect(onSubmit).toHaveBeenLastCalledWith({
      tiers: [
        { min_amount: 100, percentage: 5 },
        { min_amount: 250, percentage: 12 },
      ],
    });
  });

  it('reorders with the buttons and with Alt+arrows, keeping focus on the moved row', () => {
    renderForm({
      id: 'p1',
      tiers: [
        { min_amount: 1, percentage: 1 },
        { min_amount: 2, percentage: 2 },
        { min_amount: 3, percentage: 3 },
      ],
    });
    const down = screen.getByRole('button', { name: 'Move tier 1 down' });
    fireEvent.click(down);
    expect(valuesOf().map((r) => r[0])).toEqual(['2', '1', '3']);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Move tier 2 down' }));
    expect(screen.getByRole('button', { name: 'Move tier 1 up' })).toHaveProperty('disabled', true);

    const input = within(rowsOf()[2]!).getAllByRole('spinbutton')[0]!;
    input.focus();
    fireEvent.keyDown(input, { key: 'ArrowUp', altKey: true });
    expect(valuesOf().map((r) => r[0])).toEqual(['2', '3', '1']);
    expect(document.activeElement).toBe(input);
    fireEvent.keyDown(input, { key: 'ArrowUp' });
    expect(valuesOf().map((r) => r[0])).toEqual(['2', '3', '1']);
  });

  it('removes a row and moves focus to the next row’s remove button', () => {
    renderForm({
      id: 'p1',
      tiers: [
        { min_amount: 1, percentage: 1 },
        { min_amount: 2, percentage: 2 },
      ],
    });
    fireEvent.click(screen.getByRole('button', { name: 'Remove tier 1' }));
    expect(valuesOf()).toEqual([['2', '2']]);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Remove tier 1' }));
    fireEvent.click(screen.getByRole('button', { name: 'Remove tier 1' }));
    expect(screen.getByText('No spend tiers yet.')).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Add tier' }));
  });

  it('shows a row’s problems once focus leaves it, and all of them when a save fails', () => {
    const { onSubmit, submit } = renderForm({
      id: 'p1',
      tiers: [
        { min_amount: 1, percentage: 1 },
        { min_amount: 2, percentage: 2 },
      ],
    });
    const [first, second] = rowsOf();
    type(within(first!).getByRole('spinbutton', { name: 'Percent off' }), '150');
    type(within(second!).getByRole('spinbutton', { name: 'Percent off' }), '200');
    expect(screen.queryByText('At most 100% off.')).toBeNull();
    fireEvent.blur(first!.closest('li')!, { relatedTarget: document.body });
    expect(within(first!).getByText('At most 100% off.')).toBeTruthy();
    expect(within(second!).queryByText('At most 100% off.')).toBeNull();
    submit();
    expect(onSubmit).not.toHaveBeenCalled();
    expect(screen.getByRole('alert').textContent).toBe('Tier 1: at most 100% off.');
    expect(within(second!).getByText('At most 100% off.')).toBeTruthy();
    expect(document.activeElement).toBe(within(first!).getByText('At most 100% off.'));
  });
});

describe('RowsField read-only', () => {
  it('renders a compact table of the rows, not JSON', () => {
    render(
      <FieldValue
        field={tiers}
        record={{ tiers: '[{"min_amount":100,"percentage":5},{"min_amount":250,"percentage":10}]' }}
        context={{ refLabels: new Map(), fallbackCurrency: undefined }}
      />,
    );
    const table = screen.getByRole('table');
    expect(
      within(table)
        .getAllByRole('columnheader')
        .map((h) => h.textContent),
    ).toEqual(['tier#', 'Spend from', 'Percent off']);
    expect(
      within(table)
        .getAllByRole('row')
        .slice(1)
        .map((row) => row.textContent),
    ).toEqual(['11005%', '225010%']);
    expect(table.textContent).not.toContain('{');
  });

  it('shows a dash for no rows', () => {
    const { container } = render(
      <FieldValue
        field={tiers}
        record={{ tiers: [] }}
        context={{ refLabels: new Map(), fallbackCurrency: undefined }}
      />,
    );
    expect(container.textContent).toBe('—');
  });
});
