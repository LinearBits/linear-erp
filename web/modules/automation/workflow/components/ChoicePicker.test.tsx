// @vitest-environment happy-dom
import { useState } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ChoicePicker, type Choice } from './ChoicePicker';

const CHOICES: readonly Choice[] = [
  { value: 'Lead', label: 'Lead', group: 'CRM' },
  { value: 'SalesOrder', label: 'Sales order', group: 'Sales' },
  { value: 'Return', label: 'Return', group: 'Sales', note: 'app turned off' },
  { value: 'SalesGoal', label: 'Goal', group: 'Sales' },
];

function Picker({
  start = '',
  onChange = () => undefined,
  onType,
}: {
  readonly start?: string;
  readonly onChange?: (value: string) => void;
  readonly onType?: (text: string) => void;
}) {
  const [value, setValue] = useState(start);
  return (
    <ChoicePicker
      label="Record type"
      value={value}
      choices={CHOICES}
      onChange={(next) => {
        setValue(next);
        onChange(next);
      }}
      onType={onType}
      clearable
    />
  );
}

const field = () => screen.getByRole<HTMLInputElement>('combobox', { name: 'Record type' });
const options = () => screen.queryAllByRole('option').map((option) => option.textContent);

afterEach(cleanup);

describe('ChoicePicker', () => {
  it('lists the choices by group once it is opened, and takes the one that is clicked', () => {
    const onChange = vi.fn();
    render(<Picker onChange={onChange} />);
    expect(options()).toEqual([]);
    fireEvent.focus(field());
    expect(
      within(screen.getByRole('group', { name: 'Sales' })).getAllByRole('option'),
    ).toHaveLength(3);
    fireEvent.click(screen.getByRole('option', { name: 'Sales order' }));
    expect(onChange).toHaveBeenCalledWith('SalesOrder');
    expect(field().value).toBe('Sales order');
    expect(options()).toEqual([]);
  });

  it('finds by name first, then by group and code', () => {
    render(<Picker />);
    fireEvent.focus(field());
    fireEvent.change(field(), { target: { value: 'sales' } });
    // "Goal" has "sales" only in its group and its code.
    expect(options()).toEqual(['Sales order', 'Returnapp turned off', 'Goal']);
    fireEvent.change(field(), { target: { value: 'nothing like it' } });
    expect(options()).toEqual([]);
    expect(screen.getByRole('status').textContent).toBe('Nothing matches');
  });

  it('works from the keyboard: arrows, Enter, and Escape without a change', () => {
    const onChange = vi.fn();
    render(<Picker onChange={onChange} />);
    fireEvent.focus(field());
    fireEvent.keyDown(field(), { key: 'ArrowDown' });
    fireEvent.keyDown(field(), { key: 'ArrowDown' });
    const active = field().getAttribute('aria-activedescendant');
    expect(document.getElementById(active ?? '')?.textContent).toContain('Return');
    fireEvent.keyDown(field(), { key: 'Escape' });
    expect(options()).toEqual([]);
    expect(onChange).not.toHaveBeenCalled();
    fireEvent.keyDown(field(), { key: 'ArrowDown' });
    fireEvent.keyDown(field(), { key: 'Enter' });
    expect(onChange).toHaveBeenCalledWith('Lead');
  });

  it('takes a text that is not on the list only where that is allowed', () => {
    const onType = vi.fn();
    const { rerender } = render(<Picker />);
    fireEvent.focus(field());
    fireEvent.change(field(), { target: { value: 'Widget' } });
    expect(options()).toEqual([]);
    rerender(<Picker onType={onType} />);
    expect(options()).toEqual(['Use “Widget”']);
    fireEvent.keyDown(field(), { key: 'Enter' });
    expect(onType).toHaveBeenCalledWith('Widget');
  });

  it('opens by itself where a button brought it up', () => {
    render(
      <ChoicePicker
        label="Record type"
        value=""
        choices={CHOICES}
        onChange={() => undefined}
        openAtOnce
      />,
    );
    expect(document.activeElement).toBe(field());
    expect(options()).toHaveLength(4);
  });

  it('shows a value it does not know, and clears it', () => {
    const onChange = vi.fn();
    render(<Picker start="Widget" onChange={onChange} />);
    expect(field().value).toBe('Widget');
    fireEvent.click(screen.getByRole('button', { name: 'Clear record type' }));
    expect(onChange).toHaveBeenCalledWith('');
  });
});
