// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  issue: vi.fn(),
  announce: vi.fn(),
  drawersError: null as string | null,
}));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce: mocks.announce,
}));
vi.mock('../lib/giftCardsApi', () => ({
  issueGiftCard: mocks.issue,
  loadGiftCard: vi.fn(),
  invalidateGiftCards: vi.fn(),
  useOpenDrawers: () => ({
    data: {
      items: [{ id: 's1', register_name: 'Front', session_number: 'S-1' }],
      total: 1,
    },
    error: mocks.drawersError,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: ({ label }: { readonly label: string }) => <input aria-label={label} />,
}));

import { FundSheet } from './FundSheet';

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.drawersError = null;
});

function openIssue(onClose = vi.fn()) {
  render(
    <FundSheet target={{ kind: 'issue' }} currency="USD" onClose={onClose} onIssued={vi.fn()} />,
  );
  return onClose;
}

const amount = () => screen.getByRole('textbox', { name: 'Amount (USD)' });

describe('FundSheet', () => {
  it('puts a bad amount on its field and focuses it instead of sending', () => {
    openIssue();
    fireEvent.click(screen.getByRole('button', { name: 'Issue card' }));
    expect(amount().getAttribute('aria-invalid')).toBe('true');
    expect(amount().getAttribute('aria-required')).toBe('true');
    expect(document.activeElement).toBe(amount());
    expect(
      screen.getByText('Enter an amount greater than zero, with up to 2 decimals.'),
    ).toBeTruthy();
    expect(mocks.issue).not.toHaveBeenCalled();
  });

  it('leaves focus in the amount when the open tills cannot be read', () => {
    const sheet = () => (
      <FundSheet target={{ kind: 'issue' }} currency="USD" onClose={vi.fn()} onIssued={vi.fn()} />
    );
    const view = render(sheet());
    amount().focus();
    mocks.drawersError = 'Offline';
    view.rerender(sheet());
    const notice = screen.getByText(/Could not load open tills\./).closest('[role="status"]');
    expect(notice?.textContent).toContain('Offline');
    expect(document.activeElement).toBe(amount());
    expect(mocks.announce).toHaveBeenCalledWith('Could not load open tills. Offline', 'polite', {
      merge: true,
    });
    view.rerender(sheet());
    expect(
      mocks.announce.mock.calls.filter(([text]) => String(text).includes('open tills')),
    ).toHaveLength(1);
  });

  it('asks before dropping an entered amount and closes at once when untouched', () => {
    const onClose = openIssue();
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(onClose).toHaveBeenCalledTimes(1);

    fireEvent.change(amount(), { target: { value: '25' } });
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }));
    expect(screen.getByText('Discard changes?')).toBeTruthy();
    expect(onClose).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(onClose).toHaveBeenCalledTimes(2);
  });
});
