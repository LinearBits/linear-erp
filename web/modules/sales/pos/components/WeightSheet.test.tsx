// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { measuredUnit } from '../lib/measured';
import { WeightSheet } from './WeightSheet';

afterEach(cleanup);

const show = (quantity?: number) => {
  const onApply = vi.fn();
  render(
    <WeightSheet
      name="Cumin"
      unit={measuredUnit('kg')!}
      unitPrice={600}
      quantity={quantity}
      currency="EGP"
      decimals={2}
      money={(n) => `EGP ${n.toFixed(2)}`}
      onApply={onApply}
      onClose={vi.fn()}
    />,
  );
  return onApply;
};

it('adds a usual weight in one tap', () => {
  const onApply = show();
  fireEvent.click(screen.getByRole('button', { name: /^250 g/ }));
  expect(onApply).toHaveBeenCalledWith(0.25);
});

it('takes grams from the number pad and says what they come to', () => {
  const onApply = show();
  for (const digit of ['1', '7', '5']) {
    fireEvent.click(screen.getByRole('button', { name: digit }));
  }
  fireEvent.click(screen.getByRole('button', { name: /Add 175 g · EGP 105.00/ }));
  expect(onApply).toHaveBeenCalledWith(0.175);
});

it('reads grams typed in Arabic digits, and no fraction of one', () => {
  const onApply = show();
  const box = screen.getByRole('textbox', { name: 'Amount in g' });
  fireEvent.change(box, { target: { value: '0.5' } });
  expect(screen.getByRole('button', { name: 'Add to the order' })).toHaveProperty('disabled', true);
  fireEvent.change(box, { target: { value: '٢٥٠' } });
  fireEvent.click(screen.getByRole('button', { name: /Add 250 g/ }));
  expect(onApply).toHaveBeenCalledWith(0.25);
});

it('weighs out an amount of money', () => {
  const onApply = show();
  fireEvent.click(screen.getByRole('button', { name: 'EGP worth' }));
  for (const digit of ['1', '5', '0']) {
    fireEvent.click(screen.getByRole('button', { name: digit }));
  }
  fireEvent.click(screen.getByRole('button', { name: /Add 250 g/ }));
  expect(onApply).toHaveBeenCalledWith(0.25);
});
