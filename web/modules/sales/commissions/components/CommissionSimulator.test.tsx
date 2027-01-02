// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { CommissionSimulator } from './CommissionSimulator';

const { callErpFunction, toastPush } = vi.hoisted(() => ({
  callErpFunction: vi.fn(),
  toastPush: vi.fn(),
}));

vi.mock('@linearbits/sdk/ui', async (original) => ({
  ...(await original<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toastPush }),
}));

vi.mock('@erp-platform/api/client', async (original) => ({
  ...(await original<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (...args: unknown[]) => callErpFunction(...args),
}));

vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({
    label,
    value,
    onChange,
  }: {
    label: string;
    value: string;
    onChange: (value: string) => void;
  }) => (
    <input
      aria-label={label}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
  ),
}));

beforeEach(() => {
  callErpFunction.mockReset();
  toastPush.mockReset();
});

afterEach(() => {
  cleanup();
});

describe('CommissionSimulator busy locking', () => {
  it('blocks closing, channel switches, and input edits while calculating a preview', async () => {
    let resolvePreview!: (v: unknown) => void;
    callErpFunction.mockImplementation(
      () =>
        new Promise((resolve) => {
          resolvePreview = resolve;
        }),
    );

    render(
      <MemoryRouter>
        <CommissionSimulator money={(n) => `$${n.toFixed(2)}`} />
      </MemoryRouter>,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Simulate' }));
    const employee = screen.getByLabelText('Employee') as HTMLInputElement;
    fireEvent.change(employee, { target: { value: 'emp-1' } });

    const preview = screen.getByRole('button', { name: 'Preview payout' }) as HTMLButtonElement;
    await act(async () => {
      fireEvent.submit(preview.form!);
    });

    const closeButtons = screen.getAllByRole('button', { name: 'Close' });
    expect(closeButtons.at(-1)).toHaveProperty('disabled', true);
    fireEvent.click(closeButtons[0]!);
    expect(screen.getByRole('dialog')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Calculating…' })).toHaveProperty('disabled', true);
    expect(screen.getByRole('button', { name: 'Invoice' })).toHaveProperty('disabled', true);
    expect(screen.getByLabelText(/^Pre-tax sale total/)).toHaveProperty('disabled', true);
    expect(employee.closest('[inert]')).not.toBeNull();

    // Closing via Escape or attempting to change RefPicker while busy is ignored.
    fireEvent.keyDown(document.body, { key: 'Escape' });
    fireEvent.change(employee, { target: { value: 'emp-2' } });
    expect(screen.getByRole('dialog')).toBeTruthy();
    expect(employee.value).toBe('emp-1');

    await act(async () => {
      resolvePreview({ commission_amount: 42 });
    });
    expect(screen.getByText('$42.00')).toBeTruthy();
  });
});
