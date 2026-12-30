// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({ request: vi.fn() }));

vi.mock('@erp-platform/api/client', () => ({
  erpRequest: mocks.request,
  getEntity: vi.fn(),
  listEntities: vi.fn(),
  updateEntity: vi.fn(),
}));

import { BalanceCheck } from './BalanceCheck';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

function check(code: string, onOpen = vi.fn()) {
  render(<BalanceCheck currency="USD" onOpen={onOpen} />);
  fireEvent.change(screen.getByRole('textbox', { name: 'Card number' }), {
    target: { value: code },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Check' }));
  return onOpen;
}

describe('BalanceCheck', () => {
  it('hides a previous balance and its actions when the number changes', async () => {
    mocks.request.mockResolvedValue({
      data: {
        id: 'g7',
        card_number: 'GC-7',
        balance: 20,
        initial_balance: 50,
        status: 'active',
        expires_at: '2020-01-01',
      },
    });
    check('GC-7');
    expect(await screen.findByText('Expired')).toBeTruthy();
    fireEvent.change(screen.getByRole('textbox', { name: 'Card number' }), {
      target: { value: 'GC-8' },
    });
    expect(screen.queryByRole('button', { name: 'Open card' })).toBeNull();
    expect(screen.queryByText('$20.00')).toBeNull();
    expect(mocks.request).toHaveBeenCalledOnce();
  });

  it('reads a card by its number and opens it', async () => {
    mocks.request.mockResolvedValue({
      data: {
        id: 'g7',
        card_number: 'GC-7',
        balance: 20,
        initial_balance: 50,
        status: 'active',
      },
    });
    const onOpen = check('GC-7');
    expect(await screen.findByText('$20.00')).toBeTruthy();
    expect(mocks.request).toHaveBeenCalledWith(
      '/api/v1/giftcards/balance/GC-7',
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Open card' }));
    expect(onOpen).toHaveBeenCalledWith('g7');
  });

  it('looks the number up trimmed and upper-cased, however it was typed', async () => {
    mocks.request.mockResolvedValue({
      data: { id: 'g9', card_number: 'GC-9AB', balance: 5, initial_balance: 5, status: 'active' },
    });
    check('  gc-9ab ');
    expect(await screen.findByText('$5.00')).toBeTruthy();
    expect(mocks.request).toHaveBeenCalledWith(
      '/api/v1/giftcards/balance/GC-9AB',
      expect.objectContaining({ signal: expect.any(AbortSignal) }),
    );
  });

  it('reads the card afresh on every check, even one made before', async () => {
    const answer = (balance: number) => ({
      data: { id: 'g8', card_number: 'GC-8', balance, initial_balance: 50, status: 'active' },
    });
    mocks.request.mockResolvedValue(answer(30));
    check('GC-8');
    expect(await screen.findByText('$30.00')).toBeTruthy();

    mocks.request.mockResolvedValue(answer(12));
    fireEvent.click(screen.getByRole('button', { name: 'Check' }));
    expect(await screen.findByText('$12.00')).toBeTruthy();

    cleanup();
    mocks.request.mockResolvedValue(answer(4));
    check('GC-8');
    expect(await screen.findByText('$4.00')).toBeTruthy();
    expect(mocks.request).toHaveBeenCalledTimes(3);
  });

  it('marks the number invalid when no card has it, without taking focus', async () => {
    mocks.request.mockResolvedValue({ data: null });
    check('GC-404');
    const error = await screen.findByText('No gift card has that number.');
    expect(error.getAttribute('role')).toBe('status');
    expect(error.parentElement?.closest('[aria-live]')).toBeNull();
    expect(document.activeElement).not.toBe(error);
    expect(screen.getByRole('textbox', { name: 'Card number' }).getAttribute('aria-invalid')).toBe(
      'true',
    );
  });

  it('keeps its own words for a failure the server gave none for', async () => {
    mocks.request.mockRejectedValue(Object.assign(new Error(''), { status: 502 }));
    check('GC-9');
    expect(await screen.findByText('That card could not be checked.')).toBeTruthy();
  });

  it('shows the server’s reason when it gave one', async () => {
    mocks.request.mockRejectedValue(new Error('Card service is down'));
    check('GC-9');
    expect(await screen.findByText('Card service is down')).toBeTruthy();
  });
});
