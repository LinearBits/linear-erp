// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  request: vi.fn(),
  announce: vi.fn(),
  balanceError: null as string | null,
  balanceRetrying: false,
  balance: 40,
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce: mocks.announce,
}));
vi.mock('@erp-platform/api/client', () => ({ erpRequest: mocks.request }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
}));
vi.mock('../lib/loyaltyApi', () => ({
  usePointsBalance: () => ({
    data: mocks.balanceError ? undefined : mocks.balance,
    error: mocks.balanceRetrying ? null : mocks.balanceError,
    errorStatus: null,
    loading: mocks.balanceRetrying,
    lastError: mocks.balanceError,
    reload: vi.fn(),
  }),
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

import { AdjustPointsSheet } from './AdjustPointsSheet';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.balanceError = null;
  mocks.balanceRetrying = false;
  mocks.balance = 40;
});

function openSheet(onClose = vi.fn()) {
  render(<AdjustPointsSheet open onClose={onClose} customerId="c1" />);
  return onClose;
}

const points = () => screen.getByRole('spinbutton', { name: 'Points' });

describe('AdjustPointsSheet', () => {
  it('fills a whole-point reversal and previews its fractional remainder', () => {
    mocks.balance = 40.1256;
    openSheet();
    fireEvent.click(screen.getByRole('button', { name: 'Take points back' }));
    fireEvent.click(screen.getByRole('button', { name: 'Use available whole points' }));
    expect((points() as HTMLInputElement).value).toBe('40');
    expect(screen.getByText('Holds 40.1256 points · 0.1256 after this')).toBeTruthy();
    expect(mocks.request).not.toHaveBeenCalled();
  });
  it('blocks reversal from an unreadable balance even on form submission', () => {
    mocks.balanceError = 'Offline';
    openSheet();
    fireEvent.click(screen.getByRole('button', { name: 'Take points back' }));
    fireEvent.submit(points().closest('form')!);
    expect(mocks.request).not.toHaveBeenCalled();
  });
  it('puts a refused amount on the points field and focuses it', () => {
    openSheet();
    fireEvent.click(screen.getByRole('button', { name: 'Take points back' }));
    fireEvent.change(points(), { target: { value: '90' } });
    fireEvent.submit(points().closest('form') as HTMLFormElement);
    expect(points().getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(points());
    expect(screen.getByText('They hold only 40 points.')).toBeTruthy();
    expect(mocks.request).not.toHaveBeenCalled();
  });

  it('speaks a failed balance read without taking focus from the sheet', () => {
    mocks.balanceError = 'Offline';
    openSheet();
    const notice = screen.getByText(/Could not load their balance\./).closest('[role="status"]');
    expect(notice?.textContent).toContain('Offline');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(notice?.contains(document.activeElement)).toBe(false);
    expect(mocks.announce).toHaveBeenCalledWith('Could not load their balance. Offline', 'polite', {
      merge: true,
    });
  });

  it('keeps the failed balance line, and focus on its retry, while the retry runs', () => {
    mocks.balanceError = 'Offline';
    const view = render(<AdjustPointsSheet open onClose={vi.fn()} customerId="c1" />);
    const retry = screen.getByRole('button', { name: 'Try again' });
    retry.focus();
    mocks.balanceRetrying = true;
    view.rerender(<AdjustPointsSheet open onClose={vi.fn()} customerId="c1" />);
    expect(screen.getByText(/Could not load their balance\./)).toBeTruthy();
    expect(document.activeElement).toBe(retry);
  });

  it('takes points back through the take-back route, not as a redemption', async () => {
    mocks.request.mockResolvedValue({ status: 'success' });
    const onClose = openSheet();
    fireEvent.click(screen.getByRole('button', { name: 'Take points back' }));
    fireEvent.change(points(), { target: { value: '30' } });
    await act(async () => {
      fireEvent.submit(points().closest('form') as HTMLFormElement);
    });
    expect(mocks.request).toHaveBeenCalledWith('/api/v1/loyalty/take-back', {
      method: 'POST',
      body: expect.objectContaining({ customer_id: 'c1', points: 30, reference_type: 'goodwill' }),
    });
    expect(onClose).toHaveBeenCalled();
  });

  it('keeps one reference while a submit is retried and starts a new one for the next grant', async () => {
    const reference = (call: number) =>
      (mocks.request.mock.calls[call]?.[1] as { body: { reference_id: string } }).body.reference_id;
    const submit = () =>
      act(async () => {
        fireEvent.submit(points().closest('form') as HTMLFormElement);
      });
    openSheet();
    fireEvent.change(screen.getByRole('textbox', { name: 'Reference' }), {
      target: { value: 'TKT-7' },
    });
    mocks.request.mockRejectedValueOnce(new Error('Timed out'));
    await submit();
    expect(screen.getByText('Timed out')).toBeTruthy();
    mocks.request.mockResolvedValue({ status: 'success' });
    await submit();
    expect(reference(1)).toBe(reference(0));
    expect(reference(0)).toMatch(/^TKT-7#[0-9a-z]{12}$/);

    fireEvent.change(screen.getByRole('textbox', { name: 'Reference' }), {
      target: { value: 'TKT-7' },
    });
    await submit();
    expect(reference(2)).toMatch(/^TKT-7#/);
    expect(reference(2)).not.toBe(reference(0));
  });

  it('asks before dropping edits, and closes at once when nothing changed', () => {
    const onClose = openSheet();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.change(points(), { target: { value: '250' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(2);
    expect((points() as HTMLInputElement).value).toBe('100');
  });

  it('disables form controls while saving and resets initialCustomer when closed', async () => {
    let finish!: (res: unknown) => void;
    mocks.request.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          finish = resolve;
        }),
    );
    const view = render(<AdjustPointsSheet open={false} onClose={vi.fn()} customerId="c1" />);
    view.rerender(<AdjustPointsSheet open={false} onClose={vi.fn()} customerId="c2" />);
    view.rerender(<AdjustPointsSheet open onClose={vi.fn()} customerId="c2" />);
    expect((screen.getByRole('textbox', { name: 'Customer' }) as HTMLInputElement).value).toBe(
      'c2',
    );

    await act(async () => {
      fireEvent.submit(points().closest('form') as HTMLFormElement);
    });
    expect((points() as HTMLInputElement).disabled).toBe(true);
    expect((points().closest('fieldset') as HTMLFieldSetElement).disabled).toBe(true);
    expect((screen.getByRole('textbox', { name: 'Reference' }) as HTMLInputElement).disabled).toBe(
      true,
    );
    await act(async () => finish({ status: 'success' }));
    expect((points() as HTMLInputElement).disabled).toBe(false);
  });
});
