// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(async () => ({ points_earned: 150, points_rate: 1, tier: 'Gold', multiplier: 1.5 })),
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => <input aria-label={label} value={value} onChange={(e) => onChange(e.target.value)} />,
}));

import { PointsSimulatorSheet } from './PointsSimulatorSheet';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('PointsSimulatorSheet', () => {
  it('calculates from the form, so Enter in a field runs it', async () => {
    render(
      <MemoryRouter>
        <PointsSimulatorSheet open onClose={vi.fn()} />
      </MemoryRouter>,
    );
    const calculate = screen.getByRole('button', { name: 'Calculate points' });
    expect((calculate as HTMLButtonElement).disabled).toBe(true);
    fireEvent.change(screen.getByRole('textbox', { name: 'Customer' }), {
      target: { value: 'c1' },
    });
    const amount = screen.getByRole('spinbutton', { name: 'Purchase amount' });
    fireEvent.submit(amount.closest('form') as HTMLFormElement);
    expect(await screen.findByText('150 pts')).toBeTruthy();
    expect(mocks.call).toHaveBeenCalledWith('calculateLoyaltyPoints', {
      customer_id: 'c1',
      amount: '100',
      channel: 'pos',
    });
  });

  it('asks about a purchase on the channel the points rule reads for it', async () => {
    render(
      <MemoryRouter>
        <PointsSimulatorSheet open onClose={vi.fn()} />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByRole('textbox', { name: 'Customer' }), {
      target: { value: 'c1' },
    });
    const channel = screen.getByRole<HTMLSelectElement>('combobox', { name: 'Channel' });
    expect([...channel.options].map((option) => option.value)).toEqual([
      'pos',
      'invoice',
      'web',
      'wholesale',
    ]);
    fireEvent.change(channel, { target: { value: 'invoice' } });
    fireEvent.submit(channel.closest('form') as HTMLFormElement);
    expect(await screen.findByText('150 pts')).toBeTruthy();
    expect(mocks.call).toHaveBeenCalledWith(
      'calculateLoyaltyPoints',
      expect.objectContaining({ channel: 'invoice' }),
    );
  });
});
