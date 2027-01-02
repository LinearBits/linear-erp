/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpQuickCalculator } from './ErpQuickCalculator';

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const field = (name: string) => screen.getByRole<HTMLInputElement>('textbox', { name });
const enter = (name: string, value: string) => fireEvent.change(field(name), { target: { value } });
const total = () => screen.getByRole('status', { name: 'Total' }).textContent;

describe('ErpQuickCalculator', () => {
  it('applies tax to the discounted amount and copies a plain decimal total', async () => {
    const copy = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    render(<ErpQuickCalculator onClose={vi.fn()} />);
    expect(field('Amount').inputMode).toBe('decimal');
    enter('Amount', '2000');
    expect(total()).toBe('2,000.00');
    enter('Discount %', '12.5');
    enter('Tax %', '8.875');
    expect(screen.getByText('−250.00')).toBeTruthy();
    expect(screen.getByText('+155.31')).toBeTruthy();
    expect(total()).toBe('1,905.31');
    fireEvent.click(screen.getByRole('button', { name: 'Copy total' }));
    await waitFor(() => expect(copy).toHaveBeenCalledWith('1905.31'));
  });

  it('rounds half cents at each step, accepts a decimal comma and allows a full discount', () => {
    render(<ErpQuickCalculator onClose={vi.fn()} />);
    enter('Amount', '0,15');
    enter('Discount %', '10');
    expect(total()).toBe('0.13');
    enter('Tax %', '50');
    expect(total()).toBe('0.20');
    enter('Discount %', '100');
    expect(total()).toBe('0.00');
  });

  it.each([
    ['Amount', '1e5'],
    ['Amount', '1.234'],
    ['Amount', '-10'],
    ['Discount %', '100.01'],
    ['Tax %', '-1'],
    ['Tax %', '7.23456'],
  ] as const)('prevents a misleading total for %s of %s', (name, value) => {
    render(<ErpQuickCalculator onClose={vi.fn()} />);
    enter('Amount', '100');
    enter(name, value);
    expect(field(name).getAttribute('aria-invalid')).toBe('true');
    expect(screen.getByRole('alert').id).toBe(field(name).getAttribute('aria-describedby'));
    expect(total()).toBe('—');
    expect(screen.queryByRole('button', { name: 'Copy total' })).toBeNull();
  });

  it('clears all fields on reset and keeps no entries across openings', () => {
    const close = vi.fn();
    const panel = render(<ErpQuickCalculator onClose={close} />);
    enter('Amount', '20');
    enter('Discount %', '10');
    enter('Tax %', '15');
    fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
    expect(document.activeElement).toBe(field('Amount'));
    for (const name of ['Amount', 'Discount %', 'Tax %']) expect(field(name).value).toBe('');
    enter('Amount', '10');
    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    expect(close).toHaveBeenCalledOnce();
    panel.unmount();
    render(<ErpQuickCalculator onClose={close} />);
    expect(field('Amount').value).toBe('');
    expect(screen.queryByRole('button', { name: 'Copy total' })).toBeNull();
  });
});
