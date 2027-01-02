// @vitest-environment happy-dom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';

const api = vi.hoisted(() => ({ setExpiry: vi.fn(), invalidate: vi.fn(), toast: vi.fn() }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: api.toast }),
}));
vi.mock('../lib/giftCardsApi', () => ({
  setGiftCardExpiry: api.setExpiry,
  invalidateGiftCards: api.invalidate,
}));

import { ExpiryField } from './ExpiryField';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const EXPIRED = {
  id: 'g1',
  card_number: 'GC-0001',
  balance: 0,
  status: 'EXPIRED',
  expiry_date: '2026-11-23T21:59:59.999Z',
};

describe('ExpiryField', () => {
  it('extends an expired card and says when its balance came back', async () => {
    api.setExpiry.mockResolvedValue({ ...EXPIRED, balance: 25, status: 'ACTIVE' });
    render(<ExpiryField card={EXPIRED} mayEdit currency="EGP" />);
    fireEvent.click(screen.getByRole('button', { name: 'Extend expiry' }));
    fireEvent.change(screen.getByLabelText('New expiry date'), { target: { value: '2099-06-30' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save expiry' }));
    });
    expect(api.setExpiry).toHaveBeenCalledWith('g1', '2099-06-30');
    expect(api.invalidate).toHaveBeenCalled();
    expect(api.toast).toHaveBeenCalledWith(
      expect.stringMatching(/Expiry saved; .*25(\.00)? is back on the card/),
      'success',
    );
  });

  it('refuses a past day for an expired card before asking the server', async () => {
    render(<ExpiryField card={EXPIRED} mayEdit currency="EGP" />);
    fireEvent.click(screen.getByRole('button', { name: 'Extend expiry' }));
    fireEvent.change(screen.getByLabelText('New expiry date'), { target: { value: '2020-01-01' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save expiry' }));
    });
    expect(api.setExpiry).not.toHaveBeenCalled();
    expect(screen.getByText('Pick today or a later day to bring the card back.')).toBeTruthy();
    expect(screen.getByLabelText('New expiry date').getAttribute('aria-invalid')).toBe('true');
  });

  it('refuses a past day for an active card before asking the server', async () => {
    const active = { ...EXPIRED, balance: 40, status: 'ACTIVE', expiry_date: '2099-06-30' };
    render(<ExpiryField card={active} mayEdit currency="EGP" />);
    fireEvent.click(screen.getByRole('button', { name: 'Change expiry' }));
    fireEvent.change(screen.getByLabelText('New expiry date'), { target: { value: '2020-01-01' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save expiry' }));
    });
    expect(api.setExpiry).not.toHaveBeenCalled();
    expect(
      screen.getByText('The expiry cannot be before today; to end a gift card early, cancel it.'),
    ).toBeTruthy();
    expect(screen.getByLabelText('New expiry date').getAttribute('aria-invalid')).toBe('true');
  });

  it('shows the date only to viewers who cannot edit, or on a cancelled card', () => {
    const view = render(<ExpiryField card={EXPIRED} mayEdit={false} currency="EGP" />);
    expect(screen.queryByRole('button', { name: /expiry/ })).toBeNull();
    view.rerender(
      <ExpiryField card={{ ...EXPIRED, status: 'CANCELLED' }} mayEdit currency="EGP" />,
    );
    expect(screen.queryByRole('button', { name: /expiry/ })).toBeNull();
    view.rerender(
      <ExpiryField
        card={{ ...EXPIRED, expiry_date: null, status: 'ACTIVE' }}
        mayEdit
        currency="EGP"
      />,
    );
    expect(screen.getByText('Never')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Change expiry' })).toBeTruthy();
  });

  it('takes focus to the date, and Enter saves it', async () => {
    api.setExpiry.mockResolvedValue(EXPIRED);
    render(<ExpiryField card={EXPIRED} mayEdit currency="EGP" />);
    fireEvent.click(screen.getByRole('button', { name: 'Extend expiry' }));
    const day = screen.getByLabelText('New expiry date');
    expect(document.activeElement).toBe(day);
    fireEvent.change(day, { target: { value: '2099-06-30' } });
    await act(async () => {
      fireEvent.keyDown(day, { key: 'Enter' });
    });
    expect(api.setExpiry).toHaveBeenCalledWith('g1', '2099-06-30');
  });

  it('allows extending an EXHAUSTED card and invalidates on 412 conflict', async () => {
    api.setExpiry.mockRejectedValueOnce(new ErpApiError('Stale version', 412));
    render(
      <ExpiryField
        card={{ ...EXPIRED, status: 'EXHAUSTED', updated_at: '2026-12-01T00:00:00Z' }}
        mayEdit
        currency="EGP"
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: 'Extend expiry' }));
    fireEvent.change(screen.getByLabelText('New expiry date'), { target: { value: '2099-07-01' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Save expiry' }));
    });
    expect(api.invalidate).toHaveBeenCalled();
    expect(screen.queryByRole('button', { name: 'Save expiry' })).toBeNull();
  });
});
