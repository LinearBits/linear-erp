/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { formatCount } from '@erp/kit/format';
import { BalanceActions } from './BalanceActions';

const mocks = vi.hoisted(() => ({ call: vi.fn() }));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCurrency: () => 'USD' }));

function openSheet(balance = 40) {
  render(
    <BalanceActions
      customerId="c1"
      name="Ana Silva"
      record={{ id: 'c1', account_balance: balance, store_credit_balance: 0 }}
      onPosted={vi.fn()}
    />,
  );
  fireEvent.click(screen.getByRole('button', { name: 'Credit & settlement' }));
}

const amount = () => screen.getByRole('spinbutton', { name: 'Amount' });

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe('BalanceActions', () => {
  it('starts from what is owed and puts a bad amount on its field', () => {
    openSheet();
    expect((amount() as HTMLInputElement).value).toBe('40');
    fireEvent.change(amount(), { target: { value: '' } });
    fireEvent.click(screen.getByRole('button', { name: 'Confirm' }));
    expect(amount().getAttribute('aria-invalid')).toBe('true');
    expect(document.activeElement).toBe(amount());
    expect(screen.getByText('Enter a positive amount.')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('focuses the missing goodwill reason, not an amount the browser finds off-step', () => {
    openSheet();
    fireEvent.click(screen.getByRole('button', { name: /^Goodwill credit/ }));
    fireEvent.change(amount(), { target: { value: '10.555' } });
    const own = HTMLFormElement.prototype.querySelector;
    const stepMismatch = vi
      .spyOn(HTMLFormElement.prototype, 'querySelector')
      .mockImplementation(function (this: HTMLFormElement, selector: string) {
        return selector.includes('input:invalid') ? amount() : own.call(this, selector);
      });
    try {
      fireEvent.click(screen.getByRole('button', { name: 'Confirm' }));
      const reason = screen.getByRole('textbox', { name: 'Reason' });
      expect(reason.getAttribute('aria-invalid')).toBe('true');
      expect(amount().getAttribute('aria-invalid')).not.toBe('true');
      expect(document.activeElement).toBe(reason);
      expect(mocks.call).not.toHaveBeenCalled();
    } finally {
      stepMismatch.mockRestore();
    }
  });

  it('checks goodwill credit the way the server does: a real reason, at most 100,000', async () => {
    mocks.call.mockResolvedValue({});
    openSheet();
    fireEvent.click(screen.getByRole('button', { name: /^Goodwill credit/ }));
    const reason = () => screen.getByRole('textbox', { name: 'Reason' });
    const confirm = () => fireEvent.click(screen.getByRole('button', { name: 'Confirm' }));

    fireEvent.change(amount(), { target: { value: '100000.01' } });
    fireEvent.change(reason(), { target: { value: ' ok ' } });
    confirm();
    expect(
      screen.getByText(`Goodwill credit is limited to ${formatCount(100000)} at a time.`),
    ).toBeTruthy();
    expect(screen.getByText('Write a reason of at least 3 characters.')).toBeTruthy();
    expect(amount().getAttribute('aria-invalid')).toBe('true');
    expect(reason().getAttribute('aria-invalid')).toBe('true');
    expect(mocks.call).not.toHaveBeenCalled();

    fireEvent.change(amount(), { target: { value: '100000' } });
    fireEvent.change(reason(), { target: { value: '  Late delivery ' } });
    confirm();
    await waitFor(() => expect(mocks.call).toHaveBeenCalledTimes(1));
    expect(mocks.call).toHaveBeenCalledWith(
      'issueGoodwillStoreCredit',
      expect.objectContaining({ customer_id: 'c1', amount: 100000, reason: 'Late delivery' }),
    );
  });

  it('asks before closing with edits and closes at once without', () => {
    openSheet();
    fireEvent.change(amount(), { target: { value: '25' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Keep editing' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByRole('spinbutton', { name: 'Amount' })).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Credit & settlement' }));
    expect((amount() as HTMLInputElement).value).toBe('40');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.queryByText('Discard changes?')).toBeNull();
    expect(screen.queryByRole('spinbutton', { name: 'Amount' })).toBeNull();
  });

  it('posts a retry under the first key, and the next posting under a new one', async () => {
    const realNow = Date.now;
    let later = 0;
    const clock = vi.spyOn(Date, 'now').mockImplementation(() => realNow() + (later += 1000));
    const keyOf = (call: number) =>
      (mocks.call.mock.calls[call]?.[1] as { idempotency_key?: string }).idempotency_key;
    const confirm = () => screen.getByRole('button', { name: 'Confirm' });
    try {
      mocks.call.mockRejectedValueOnce(new Error('Network down')).mockResolvedValue({});
      openSheet();
      fireEvent.click(confirm());
      await waitFor(() => expect(mocks.call).toHaveBeenCalledTimes(1));
      await waitFor(() => expect(confirm().getAttribute('aria-busy')).toBeNull());
      fireEvent.click(confirm());
      await waitFor(() => expect(mocks.call).toHaveBeenCalledTimes(2));
      expect(keyOf(0)).toBeTruthy();
      expect(keyOf(1)).toBe(keyOf(0));
      await waitFor(() => expect(screen.queryByRole('spinbutton', { name: 'Amount' })).toBeNull());

      fireEvent.click(screen.getByRole('button', { name: 'Credit & settlement' }));
      fireEvent.click(confirm());
      await waitFor(() => expect(mocks.call).toHaveBeenCalledTimes(3));
      expect(keyOf(2)).not.toBe(keyOf(0));
    } finally {
      clock.mockRestore();
    }
  });

  it('marks the form inert while submitting a balance posting', () => {
    let resolveCall: () => void = () => {};
    mocks.call.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveCall = () => resolve({});
      }),
    );
    openSheet();
    const form = screen.getByRole('form', { name: 'Settle balance due' }) as HTMLFormElement;
    expect(form.inert).toBe(false);
    fireEvent.click(screen.getByRole('button', { name: 'Confirm' }));
    expect(form.inert).toBe(true);
    resolveCall();
  });
});
