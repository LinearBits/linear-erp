// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ErpRecord } from '@erp/kit/entity';

vi.mock('../lib/giftCardsApi', () => ({
  useCardLedger: () => ({
    data: { rows: [], cards: {} },
    error: null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
  }),
  setGiftCardExpiry: vi.fn(),
  invalidateGiftCards: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));

import { CardSheet } from './GiftCardSheets';

afterEach(cleanup);

const CARD = { id: 'g1', card_number: 'GC-0001', balance: 20, initial_balance: 50 };

function sheet(card: ErpRecord, onReplaceCard = vi.fn()) {
  return (
    <MemoryRouter>
      <CardSheet
        card={card}
        currency="USD"
        busy={false}
        onClose={vi.fn()}
        onTopUp={vi.fn()}
        onResetPin={vi.fn()}
        onCancelCard={vi.fn()}
        onReplaceCard={onReplaceCard}
      />
    </MemoryRouter>
  );
}

describe('CardSheet', () => {
  it('uses the effective expiry even if the stored status still says active', () => {
    render(sheet({ ...CARD, status: 'ACTIVE', expiry_date: '2020-01-01' }));
    expect(screen.getByRole('button', { name: 'Extend expiry' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Top up' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Replace card' })).toBeNull();
  });

  it('keeps focus in the sheet when cancelling removes the Cancel card button', () => {
    const view = render(sheet({ ...CARD, balance: 0, status: 'ACTIVE' }));
    screen.getByRole('button', { name: 'Cancel card' }).focus();
    view.rerender(sheet({ ...CARD, balance: 0, status: 'CANCELLED' }));
    expect(screen.queryByRole('button', { name: 'Cancel card' })).toBeNull();
    const dialog = screen.getByRole('dialog', { name: 'GC-0001' });
    expect(dialog.contains(document.activeElement)).toBe(true);
    expect(document.activeElement?.textContent).toContain('Balance');
  });

  it('offers a replacement, not a cancel, while the card holds money, and says why', () => {
    const onReplace = vi.fn();
    render(sheet({ ...CARD, status: 'ACTIVE' }, onReplace));
    expect(screen.queryByRole('button', { name: 'Cancel card' })).toBeNull();
    const replace = screen.getByRole('button', { name: 'Replace card' });
    const why = document.getElementById(replace.getAttribute('aria-describedby') ?? '');
    expect(why?.textContent).toContain('still holds $20.00, so it can’t be cancelled');
    fireEvent.click(replace);
    expect(onReplace).toHaveBeenCalledTimes(1);
  });

  it('offers neither on an expired card that still holds money, and says why', () => {
    render(sheet({ ...CARD, status: 'EXPIRED' }));
    expect(screen.queryByRole('button', { name: 'Cancel card' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Replace card' })).toBeNull();
    expect(screen.getByText(/still holds \$20\.00, so it can’t be cancelled/)).toBeTruthy();
  });

  it('keeps Previous/Next navigation enabled when stale while disabling mutations', () => {
    render(
      <MemoryRouter>
        <CardSheet
          card={{ ...CARD, status: 'ACTIVE', balance: 0 }}
          currency="USD"
          busy={false}
          stale
          onClose={vi.fn()}
          onTopUp={vi.fn()}
          onResetPin={vi.fn()}
          onCancelCard={vi.fn()}
          onReplaceCard={vi.fn()}
          onPrevious={vi.fn()}
          onNext={vi.fn()}
        />
      </MemoryRouter>,
    );
    expect(
      (screen.getByRole('button', { name: 'Previous card' }) as HTMLButtonElement).disabled,
    ).toBe(false);
    expect((screen.getByRole('button', { name: 'Next card' }) as HTMLButtonElement).disabled).toBe(
      false,
    );
    expect((screen.getByRole('button', { name: 'Top up' }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    expect(
      (screen.getByRole('button', { name: 'Cancel card' }) as HTMLButtonElement).disabled,
    ).toBe(true);
  });
});
