// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { OrderType } from '../lib/tableService';
import { HospitalityBar } from './HospitalityBar';
import type { useKitchenOrder } from './useKitchenOrder';

function bar(orderType: OrderType | undefined) {
  const setOrderType = vi.fn();
  const kitchen = {
    table: null,
    station: 'kitchen',
    firing: false,
    pending: [],
    orderType,
    setOrderType,
    setStation: vi.fn(),
    fire: vi.fn(),
  } as unknown as ReturnType<typeof useKitchenOrder>;
  render(
    <MemoryRouter>
      <HospitalityBar kitchen={kitchen} hasLines onPickTable={vi.fn()} onSplitCheck={vi.fn()} />
    </MemoryRouter>,
  );
  return setOrderType;
}

afterEach(cleanup);

describe('HospitalityBar', () => {
  it('shows how the order is served and lets the cashier change it', () => {
    const setOrderType = bar('takeaway');
    expect(screen.getByRole('group', { name: 'Order type' })).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Takeaway' }).getAttribute('aria-pressed')).toBe(
      'true',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Delivery' }));
    expect(setOrderType).toHaveBeenCalledWith('delivery');
  });
});
