// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  request: vi.fn(),
  announce: vi.fn(),
  balanceError: null as string | null,
  balanceRetrying: false,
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
    data: mocks.balanceError ? undefined : 40,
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
});

function openSheet(onClose = vi.fn()) {
  render(<AdjustPointsSheet open onClose={onClose} customerId="c1" />);
  return onClose;
}

const points = () => screen.getByRole('spinbutton', { name: 'Points' });

describe('AdjustPointsSheet', () => {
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
});
