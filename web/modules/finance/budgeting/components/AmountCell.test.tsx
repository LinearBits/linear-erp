// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AmountCell } from './AmountCell';

afterEach(cleanup);

function cell(saving: boolean, onCommit: (amount: number) => void, decimals?: number) {
  return (
    <AmountCell
      value={100}
      label="6100 Rent, Jan 2026"
      disabled={false}
      saving={saving}
      decimals={decimals}
      onCommit={onCommit}
    />
  );
}

describe('AmountCell', () => {
  it('saves on Enter and keeps focus in the cell', () => {
    const onCommit = vi.fn();
    render(cell(false, onCommit));
    const input = screen.getByRole<HTMLInputElement>('textbox', { name: '6100 Rent, Jan 2026' });
    input.focus();
    fireEvent.change(input, { target: { value: '250' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(onCommit).toHaveBeenCalledWith(250);
    expect(document.activeElement).toBe(input);
  });

  it('saves a typed amount at the currency’s decimals', () => {
    const onCommit = vi.fn();
    const { rerender } = render(cell(false, onCommit));
    const input = screen.getByRole<HTMLInputElement>('textbox', { name: '6100 Rent, Jan 2026' });
    fireEvent.change(input, { target: { value: '250.999' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(onCommit).toHaveBeenLastCalledWith(251);
    fireEvent.change(input, { target: { value: '100.004' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(onCommit).toHaveBeenCalledTimes(1);
    expect(input.value).toBe('100');
    rerender(cell(false, onCommit, 0));
    fireEvent.change(input, { target: { value: '83.6' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(onCommit).toHaveBeenLastCalledWith(84);
  });

  it('stays focusable but read only while saving, and does not save twice', () => {
    const onCommit = vi.fn();
    const { rerender } = render(cell(false, onCommit));
    const input = screen.getByRole<HTMLInputElement>('textbox', { name: '6100 Rent, Jan 2026' });
    fireEvent.change(input, { target: { value: '250' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    rerender(cell(true, onCommit));
    expect(input.disabled).toBe(false);
    expect(input.readOnly).toBe(true);
    expect(input.getAttribute('aria-busy')).toBe('true');
    fireEvent.blur(input);
    expect(onCommit).toHaveBeenCalledTimes(1);
  });

  it('marks a typed value that is not an amount and resets on Escape', () => {
    const onCommit = vi.fn();
    render(cell(false, onCommit));
    const input = screen.getByRole<HTMLInputElement>('textbox', { name: '6100 Rent, Jan 2026' });
    fireEvent.change(input, { target: { value: 'abc' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(input.getAttribute('aria-invalid')).toBe('true');
    fireEvent.keyDown(input, { key: 'Escape' });
    expect(input.value).toBe('100');
    expect(input.hasAttribute('aria-invalid')).toBe(false);
    expect(onCommit).not.toHaveBeenCalled();
  });

  it('does not re-commit an unchanged draft on blur and resets draft after failed save', () => {
    const onCommit = vi.fn();
    const { rerender } = render(cell(false, onCommit));
    const input = screen.getByRole<HTMLInputElement>('textbox', { name: '6100 Rent, Jan 2026' });
    fireEvent.change(input, { target: { value: '250' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    expect(onCommit).toHaveBeenCalledTimes(1);
    fireEvent.blur(input);
    expect(onCommit).toHaveBeenCalledTimes(1);

    rerender(cell(true, onCommit));
    rerender(cell(false, onCommit));
    expect(input.value).toBe('100');
  });
});
