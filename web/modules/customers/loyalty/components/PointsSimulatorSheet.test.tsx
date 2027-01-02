// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  toastPush: vi.fn(),
  call: vi.fn(async () => ({
    points_earned: 150,
    points_rate: 1,
    tier: 'Gold',
    multiplier: 1.5,
    previous_balance: '10',
    new_balance: '160',
  })),
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: mocks.toastPush }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp/components/automationAccess', () => ({
  useAutomationAccess: () => ({ editRules: false }),
}));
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
  it('uses the quoted balance and compares all channels, even when one fails', async () => {
    mocks.call
      .mockResolvedValueOnce({
        points_earned: 1.1256,
        points_rate: 1,
        tier: 'Gold',
        multiplier: 1.5,
        previous_balance: '12.25',
        new_balance: '13.3756',
      })
      .mockRejectedValueOnce(new Error('Invoice unavailable'));
    render(
      <MemoryRouter>
        <PointsSimulatorSheet open onClose={vi.fn()} />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByRole('textbox', { name: 'Customer' }), {
      target: { value: 'c1' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Compare channels' }));
    expect(await screen.findByText('Projected balance: 12.25 → 13.3756')).toBeTruthy();
    const comparison = within(screen.getByLabelText('Channel comparison'));
    expect(comparison.getByText('1.1256 pts')).toBeTruthy();
    expect(comparison.getByText('Unavailable')).toBeTruthy();
    expect(mocks.call).toHaveBeenCalledTimes(4);
    expect(screen.getByRole('button', { name: 'Copy estimate' })).toBeTruthy();
  });

  it('drops an older result after a new calculation starts', async () => {
    let finish!: (answer: Awaited<ReturnType<typeof mocks.call>>) => void;
    mocks.call.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    render(
      <MemoryRouter>
        <PointsSimulatorSheet open onClose={vi.fn()} />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByRole('textbox', { name: 'Customer' }), {
      target: { value: 'c1' },
    });
    const calculate = screen.getByRole('button', { name: 'Calculate points' });
    fireEvent.click(calculate);
    fireEvent.change(screen.getByRole('spinbutton', { name: 'Purchase amount' }), {
      target: { value: '200' },
    });
    fireEvent.click(calculate);
    expect(await screen.findByText('150 pts')).toBeTruthy();
    await act(async () =>
      finish({
        points_earned: 50,
        points_rate: 1,
        tier: 'Gold',
        multiplier: 1,
        previous_balance: '10',
        new_balance: '60',
      }),
    );
    expect(screen.queryByText('50 pts')).toBeNull();
    expect(screen.getByText('150 pts')).toBeTruthy();
  });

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
    const channel = screen.getByRole('radiogroup', { name: 'Channel' });
    const radios = [...channel.querySelectorAll<HTMLInputElement>('input[type="radio"]')];
    expect(radios.map((input) => input.value)).toEqual(['pos', 'invoice', 'web', 'wholesale']);
    fireEvent.click(screen.getByRole('radio', { name: 'Paid invoice' }));
    fireEvent.submit(channel.closest('form') as HTMLFormElement);
    expect(await screen.findByText('150 pts')).toBeTruthy();
    expect(mocks.call).toHaveBeenCalledWith(
      'calculateLoyaltyPoints',
      expect.objectContaining({ channel: 'invoice' }),
    );
  });

  it('handles non-numeric results safely and toasts when all channel comparisons fail', async () => {
    mocks.call.mockResolvedValueOnce({
      points_earned: 'not-a-number',
      points_rate: 'bad',
      multiplier: 'bad',
    });
    render(
      <MemoryRouter>
        <PointsSimulatorSheet open onClose={vi.fn()} />
      </MemoryRouter>,
    );
    fireEvent.change(screen.getByRole('textbox', { name: 'Customer' }), {
      target: { value: 'c1' },
    });
    fireEvent.submit(
      screen
        .getByRole('spinbutton', { name: 'Purchase amount' })
        .closest('form') as HTMLFormElement,
    );
    expect(await screen.findByText('0 pts')).toBeTruthy();
    expect(screen.getByText(/Rate: 0 pts\/unit · Multiplier: 1×/)).toBeTruthy();

    mocks.call.mockRejectedValue(new Error('Rules engine offline'));
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Compare channels' }));
    });
    expect(mocks.toastPush).toHaveBeenCalledWith('Rules engine offline', 'error');
  });
});
