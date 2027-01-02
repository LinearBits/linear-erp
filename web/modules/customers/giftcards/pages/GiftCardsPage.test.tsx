// @vitest-environment happy-dom
import { act, cleanup, fireEvent, screen, within } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { updateErpPrefs } from '@erp/hooks/useErpPrefs';
import {
  announce,
  CARD,
  figures,
  FIGURES,
  list,
  opened,
  pageTree,
  reload,
  renderPage,
  search,
  writes,
} from './GiftCardsPage.fixture';

describe('GiftCardsPage', () => {
  it('invalidates a cancellation review if the card balance changes', () => {
    list.data = { items: [{ ...CARD, balance: 0 }], total: 1 };
    const view = renderPage('/?record=g1');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel card' }));
    list.data = { items: [CARD], total: 1 };
    view.rerender(pageTree('/?record=g1'));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(writes.cancel).not.toHaveBeenCalled();
  });

  it('stops a pending recognition check when the displayed figures change', async () => {
    let finish!: (data: unknown) => void;
    writes.outstanding.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    const view = renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Recognize expired balances' }));
    fireEvent.click(screen.getByRole('button', { name: /^Recognize \$/ }));
    figures.data = { ...FIGURES, expiredValue: 80 };
    view.rerender(pageTree());
    await act(async () => finish(FIGURES));
    expect(writes.breakage).not.toHaveBeenCalled();
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('resets paging on issue date sort and filters the current page with separate currency totals', () => {
    list.data = {
      items: [
        { ...CARD, currency: 'USD', expiry_date: '2020-01-01' },
        { ...CARD, id: 'g2', card_number: 'GC-0002', currency: 'EUR', balance: 10 },
      ],
      total: 30,
    };
    renderPage('/?page=1');
    fireEvent.change(screen.getByLabelText('Issue date order'), { target: { value: 'oldest' } });
    expect(search()).toBe('?order=oldest');
    expect(screen.getByText(/Shown balances/).textContent).toMatch(/20.*10/);
    fireEvent.change(screen.getByLabelText('Filter this page'), { target: { value: 'expired' } });
    expect(screen.getByText('1 of 2 cards on this page')).toBeTruthy();
    expect(screen.getByText(/Shown balances/).textContent).not.toContain('10');
    expect(screen.queryByText('GC-0002')).toBeNull();
  });

  it('selects neighboring cards and refreshes the exact card in the sheet', () => {
    list.data = { items: [CARD, { ...CARD, id: 'g2', card_number: 'GC-0002' }], total: 2 };
    renderPage('/?record=g1');
    expect(screen.getByRole('button', { name: 'Copy card number' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Next card' }));
    expect(search()).toBe('?record=g2');
    fireEvent.click(screen.getByRole('button', { name: 'Refresh card' }));
    expect(reload).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByRole('button', { name: 'Previous card' }));
    expect(search()).toBe('?record=g1');
  });

  it('closes the cancel confirmation on navigation and cannot use it for another card', () => {
    list.data = {
      items: [
        { ...CARD, balance: 0 },
        { ...CARD, id: 'g2', balance: 0 },
      ],
      total: 2,
    };
    renderPage('/?record=g2', '/?record=g1');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel card' }));
    fireEvent.click(screen.getByText('Go back'));
    expect(screen.queryByRole('alertdialog')).toBeNull();
    expect(writes.cancel).not.toHaveBeenCalled();
  });

  it('keeps a late replacement from opening another card or displaying its PIN after navigation', async () => {
    list.data = { items: [CARD, { ...CARD, id: 'g2', card_number: 'GC-0002' }], total: 2 };
    let finish!: (data: unknown) => void;
    writes.replace.mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    renderPage('/?record=g2', '/?record=g1');
    fireEvent.click(screen.getByRole('button', { name: 'Replace card' }));
    const sheet = screen.getByRole('dialog', { name: 'Replace GC-0001' });
    const submit = within(sheet).getByRole('button', { name: 'Replace card' });
    fireEvent.click(submit);
    fireEvent.click(submit);
    expect(writes.replace).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByText('Go back'));
    await act(async () =>
      finish({ id: 'g3', cardNumber: 'GC-0003', pin: '4321', replacedId: 'g1' }),
    );
    expect(search()).toBe('?record=g2');
    expect(screen.getByRole('dialog', { name: 'GC-0002' })).toBeTruthy();
    expect(screen.queryByText('4321')).toBeNull();
  });

  it('blocks writes after a failed detail read even with a listed card', () => {
    list.data = { items: [CARD], total: 1 };
    opened.error = 'Timed out';
    renderPage('/?record=g1');
    expect(screen.getByRole('button', { name: 'Replace card' }).hasAttribute('disabled')).toBe(
      true,
    );
    expect(screen.getByText(/Refresh this card/)).toBeTruthy();
  });

  it('checks the current expired card count and amount before any recognition write', async () => {
    writes.outstanding.mockResolvedValue({ ...FIGURES, expiredCards: 2 });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Recognize expired balances' }));
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /^Recognize \$/ }));
    });
    expect(writes.outstanding).toHaveBeenCalledTimes(1);
    expect(writes.breakage).not.toHaveBeenCalled();
    expect(screen.queryByRole('alertdialog')).toBeNull();
  });

  it('blocks recognition when the displayed figures are stale', () => {
    figures.error = 'Timed out';
    renderPage();
    expect(
      screen.getByRole('button', { name: 'Recognize expired balances' }).hasAttribute('disabled'),
    ).toBe(true);
    expect(writes.outstanding).not.toHaveBeenCalled();
  });

  it('lists the cards with how many are shown and when they were read', () => {
    list.data = { items: [CARD], total: 30 };
    renderPage();
    expect(screen.getByRole('table', { name: 'Gift cards' }).textContent).toContain('GC-0001');
    expect(
      screen
        .getAllByRole('status')
        .some((node) => node.textContent === 'Showing 1 of 30 gift cards'),
    ).toBe(true);
    expect(screen.getByText(/Updated/)).toBeTruthy();
  });

  it('shows a failed first read as a card inside the Cards section', () => {
    list.error = 'Offline';
    renderPage();
    const alert = within(screen.getByRole('region', { name: /Cards/ })).getByRole('alert');
    expect(alert.textContent).toContain('Could not load gift cards.');
    expect(alert.textContent).toContain('Offline');
    expect(screen.queryByRole('table', { name: 'Gift cards' })).toBeNull();
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });

  it('keeps the cards on screen with a quiet one-line notice when a reload fails', () => {
    list.data = { items: [CARD], total: 1 };
    list.error = 'Offline';
    renderPage();
    const notice = screen
      .getAllByRole('status')
      .find((node) => node.textContent?.includes('Could not load gift cards. Offline'));
    expect(notice).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(document.activeElement).toBe(document.body);
    expect(screen.getByRole('table', { name: 'Gift cards' }).textContent).toContain('GC-0001');
    fireEvent.click(within(notice as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalled();
  });

  it('keeps the quiet notice, and focus on its retry, while the cards are read again', () => {
    list.data = { items: [CARD], total: 1 };
    list.error = 'Offline';
    const view = renderPage();
    const notice = () =>
      screen
        .getAllByRole('status')
        .find((node) => node.textContent?.includes('Could not load gift cards. Offline'));
    const retry = within(notice() as HTMLElement).getByRole('button', {
      name: 'Try again',
    });
    retry.focus();
    list.retrying = true;
    view.rerender(pageTree());
    expect(notice()).toBeTruthy();
    expect(document.activeElement).toBe(retry);
    expect(screen.getByRole('table', { name: 'Gift cards' }).textContent).toContain('GC-0001');
  });

  it('says what is still owed leaves out the value left on expired cards', () => {
    list.data = { items: [CARD], total: 1 };
    renderPage();
    const tiles = screen.getByLabelText('Gift card figures').textContent ?? '';
    expect(tiles).toContain('On 1 active card not yet expired');
    expect(tiles).toMatch(/35(\.00)? left on 1 expired card is not counted/);
  });

  it('shows expired balances taken to income apart from what still waits', () => {
    list.data = { items: [CARD], total: 1 };
    figures.data = { ...FIGURES, recognizedValue: 40, recognizedCards: 2 };
    renderPage();
    const tiles = screen.getByLabelText('Gift card figures').textContent ?? '';
    expect(tiles).toContain('Expired, taken to income');
    expect(tiles).toMatch(/40(\.00)?/);
    expect(tiles).toMatch(/From 2 cards; \$?35(\.00)? on 1 card still waits to be recognized/);
  });

  it('recognizes expired balances as income after a plain-language confirm', async () => {
    list.data = { items: [CARD], total: 1 };
    figures.data = { ...FIGURES, canRecognizeBreakage: true };
    writes.outstanding.mockResolvedValue(FIGURES);
    writes.breakage.mockResolvedValue({ amount: 35, cards: 1, currency: 'USD', failed: [] });
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Recognize expired balances' }));
    const dialog = screen.getByRole('alertdialog', {
      name: 'Recognize expired balances as income?',
    });
    expect(dialog.textContent).toMatch(/left on 1 card whose expiry has passed/);
    expect(dialog.textContent).toContain('gift card breakage income');
    expect(writes.breakage).not.toHaveBeenCalled();
    await act(async () => {
      fireEvent.click(within(dialog).getByRole('button', { name: /^Recognize / }));
    });
    expect(writes.breakage).toHaveBeenCalledTimes(1);
    expect(writes.breakage).toHaveBeenCalledWith({ amount: 35, cards: 1, currency: 'USD' });
    expect(writes.toast).toHaveBeenCalledWith(
      expect.stringMatching(/35(\.00)? from 1 card recognized as income/),
      'success',
    );
  });

  it.each([
    { scenario: 'an edit-only role', capability: false, available: false },
    { scenario: 'an older summary', capability: undefined, available: true },
  ])('uses the breakage capability for $scenario', ({ capability, available }) => {
    list.data = { items: [CARD], total: 1 };
    figures.data = { ...FIGURES, canRecognizeBreakage: capability };
    renderPage();
    expect(Boolean(screen.queryByRole('button', { name: 'Recognize expired balances' }))).toBe(
      available,
    );
    expect(writes.breakage).not.toHaveBeenCalled();
  });

  it('offers no recognize action when no expired card holds value', () => {
    list.data = { items: [CARD], total: 1 };
    figures.data = { ...FIGURES, expiredValue: 0, expiredCards: 0 };
    renderPage();
    expect(screen.queryByRole('button', { name: 'Recognize expired balances' })).toBeNull();
    expect(screen.getByLabelText('Gift card figures').textContent).not.toContain(
      'Expired, taken to income',
    );
  });

  it('keeps the last figures with a quiet notice when they could not be re-read', () => {
    list.data = { items: [CARD], total: 1 };
    figures.error = 'Timed out';
    renderPage();
    const notice = screen
      .getAllByRole('status')
      .find((node) => node.textContent?.includes('Could not load gift card figures. Timed out'));
    expect(notice).toBeTruthy();
    expect(document.activeElement).toBe(document.body);
    expect(screen.getByLabelText('Gift card figures').textContent).toContain('Still owed');
  });

  it('shows only the quiet notice when the figures never loaded', () => {
    list.data = { items: [CARD], total: 1 };
    figures.data = undefined;
    figures.error = 'Timed out';
    renderPage();
    expect(screen.queryByLabelText('Gift card figures')).toBeNull();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(
      screen
        .getAllByRole('status')
        .some((node) => node.textContent?.includes('Could not load gift card figures.')),
    ).toBe(true);
    expect(announce).toHaveBeenCalledWith('Could not load gift card figures. Timed out', 'polite', {
      merge: true,
    });
    expect(document.activeElement).toBe(document.body);
  });

  it('says nothing about figures the viewer has hidden', () => {
    updateErpPrefs((prefs) => ({ ...prefs, showKpis: false }));
    list.data = { items: [CARD], total: 1 };
    figures.error = 'Timed out';
    renderPage();
    expect(screen.queryByText(/Could not load gift card figures/)).toBeNull();
    expect(screen.getByRole('button', { name: 'Show gift card figures' })).toBeTruthy();
    cleanup();
    figures.data = undefined;
    renderPage();
    expect(screen.queryByText(/Could not load gift card figures/)).toBeNull();
    expect(announce).not.toHaveBeenCalledWith(
      expect.stringContaining('gift card figures'),
      'polite',
      { merge: true },
    );
  });

  it('offers a way out when the filters hide every card', () => {
    list.data = { items: [], total: 0 };
    renderPage('/?status=ACTIVE&q=zzz');
    expect(screen.getByText('No cards match “zzz”')).toBeTruthy();
    expect(screen.getByText('Try another search or status.')).toBeTruthy();
    expect(screen.queryByText('Issue your first gift card')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(search()).toBe('');
    const field = screen.getByRole('searchbox', { name: 'Search cards' });
    expect((field as HTMLInputElement).value).toBe('');
    expect(document.activeElement).toBe(field);
  });

  it('names the cards, not a search, when only the status hides them', () => {
    list.data = { items: [], total: 0 };
    renderPage('/?status=EXPIRED');
    expect(screen.getByText('No cards match')).toBeTruthy();
  });

  it('keeps the first-run empty state, with the issue action, when there are no cards', () => {
    list.data = { items: [], total: 0 };
    renderPage();
    expect(screen.getByText('Issue your first gift card')).toBeTruthy();
    expect(screen.getByText(/^Issue a card here or sell one at the till/)).toBeTruthy();
    const issue = screen.getAllByRole('button', { name: 'Issue gift card' });
    expect(issue.filter((b) => b.getAttribute('aria-keyshortcuts') === 'n')).toHaveLength(1);
    expect(screen.queryByText(/No matches/)).toBeNull();
  });

  it('lists the n key in the shortcuts sheet under the issue wording', () => {
    list.data = { items: [CARD], total: 1 };
    renderPage();
    expect(screen.getByTestId('shortcuts').textContent).toContain('n: Issue gift card');
  });

  it('moves a page past the last one back to the last page instead of an empty list', () => {
    list.data = { items: [], total: 30 };
    list.pages = { 1: { items: [CARD], total: 30 } };
    renderPage('/?page=5');
    expect(search()).toBe('?page=1');
    expect(screen.getByRole('table', { name: 'Gift cards' }).textContent).toContain('GC-0001');
    expect(screen.queryByText('Issue your first gift card')).toBeNull();
  });

  it('moves a page past a filtered list back to its first page', () => {
    list.data = { items: [], total: 0 };
    renderPage('/?status=EXPIRED&page=3');
    expect(search()).toBe('?status=EXPIRED');
    expect(screen.getByText('No cards match')).toBeTruthy();
  });

  it('names the n shortcut and moves through the cards with j and Enter', () => {
    list.data = {
      items: [CARD, { ...CARD, id: 'g2', card_number: 'GC-0002' }],
      total: 2,
    };
    renderPage();
    const issue = within(screen.getByRole('group', { name: 'Card filters' })).getByRole('button', {
      name: 'Issue gift card',
    });
    expect(issue.getAttribute('aria-keyshortcuts')).toBe('n');

    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'j' });
    const rows = within(screen.getByRole('table', { name: 'Gift cards' })).getAllByRole('row');
    expect(rows.find((row) => row.dataset['active'] === 'true')?.textContent).toContain('GC-0002');
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(search()).toBe('?record=g2');
  });

  it('marks the tile under the cursor in the cards layout', () => {
    list.data = {
      items: [CARD, { ...CARD, id: 'g2', card_number: 'GC-0002' }],
      total: 2,
    };
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Cards' }));
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'j' });
    const tiles = within(screen.getByRole('list', { name: 'Gift cards' })).getAllByRole('button');
    expect(tiles.filter((tile) => tile.dataset['active'] === 'true')).toHaveLength(1);
    expect(tiles[1]?.dataset['active']).toBe('true');
  });

  it('adds a history step for a status filter, so Back undoes it', () => {
    list.data = { items: [CARD], total: 75 };
    renderPage('/?page=2');
    fireEvent.click(
      within(screen.getByRole('group', { name: 'Status' })).getByRole('button', { name: 'Active' }),
    );
    expect(search()).toBe('?status=ACTIVE');
    fireEvent.click(screen.getByRole('button', { name: 'Go back' }));
    expect(search()).toBe('?page=2');
  });

  it('adds no history step when the status already chosen is pressed again', () => {
    list.data = { items: [CARD], total: 75 };
    renderPage('/', '/?status=ACTIVE&page=2');
    fireEvent.click(
      within(screen.getByRole('group', { name: 'Status' })).getByRole('button', { name: 'Active' }),
    );
    expect(search()).toBe('?status=ACTIVE');
    fireEvent.click(screen.getByRole('button', { name: 'Go back' }));
    expect(search()).toBe('');
  });

  it('writes the search once typing rests, back to the first page', () => {
    vi.useFakeTimers();
    try {
      list.data = { items: [CARD], total: 30 };
      renderPage('/?page=1');
      fireEvent.change(screen.getByRole('searchbox', { name: 'Search cards' }), {
        target: { value: 'GC' },
      });
      expect(search()).toBe('?page=1');
      act(() => {
        vi.advanceTimersByTime(299);
      });
      expect(search()).toBe('?page=1');
      act(() => {
        vi.advanceTimersByTime(1);
      });
      expect(search()).toBe('?q=GC');
    } finally {
      vi.useRealTimers();
    }
  });

  it('clears the search and returns to the first page at once', () => {
    list.data = { items: [CARD], total: 30 };
    renderPage('/?q=GC&page=1');
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(search()).toBe('');
  });

  it('follows the address when Back changes the search', () => {
    list.data = { items: [CARD], total: 1 };
    renderPage('/', '/?q=GC-9');
    const field = () =>
      screen.getByRole('searchbox', {
        name: 'Search cards',
      }) as HTMLInputElement;
    expect(field().value).toBe('GC-9');
    fireEvent.click(screen.getByRole('button', { name: 'Go back' }));
    expect(field().value).toBe('');
  });

  it('prints the filters as parameters and leaves the balance check off paper', () => {
    list.data = { items: [CARD], total: 1 };
    renderPage('/?status=ACTIVE&q=GC');
    expect(screen.getByRole('group', { name: 'Card filters' }).getAttribute('data-print')).toBe(
      'params',
    );
    const box = screen.getByRole('searchbox', { name: 'Search cards' }).closest('.erp-search');
    expect(box?.getAttribute('data-print-text')).toBe('Search: “GC”');
    expect(box?.hasAttribute('data-print')).toBe(false);
    expect(screen.queryByText('Search: “GC”')).toBeNull();
    expect(
      screen.getByRole('switch', { name: 'Show dates' }).closest('[data-print="hide"]'),
    ).toBeTruthy();
    const inspector = screen.getByRole('complementary', {
      name: 'Check a balance',
    });
    expect(inspector.getAttribute('data-print')).toBe('hide');
  });

  it('names the way out of the cancel confirm apart from cancelling the card', () => {
    list.data = { items: [{ ...CARD, balance: 0 }], total: 1 };
    renderPage('/?record=g1');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel card' }));
    const confirm = screen.getByRole('alertdialog', {
      name: 'Cancel this gift card?',
    });
    expect(within(confirm).getByRole('button', { name: 'Keep card' })).toBeTruthy();
    expect(within(confirm).queryByRole('button', { name: 'Cancel' })).toBeNull();
  });

  it('shows the server’s refusal to cancel a card that now holds money, and closes the confirm', async () => {
    list.data = { items: [{ ...CARD, balance: 0 }], total: 1 };
    writes.cancel.mockRejectedValue(
      Object.assign(new Error('This card still holds money; replace it instead.'), {
        status: 409,
      }),
    );
    renderPage('/?record=g1');
    fireEvent.click(screen.getByRole('button', { name: 'Cancel card' }));
    const confirm = screen.getByRole('alertdialog', { name: 'Cancel this gift card?' });
    await act(async () => {
      fireEvent.click(within(confirm).getByRole('button', { name: 'Cancel card' }));
    });
    expect(writes.toast).toHaveBeenCalledWith(
      'This card still holds money; replace it instead.',
      'error',
    );
    expect(screen.queryByRole('alertdialog', { name: 'Cancel this gift card?' })).toBeNull();
  });

  it('replaces a card that holds money, shows the new number and PIN once, and opens the new card', async () => {
    list.data = { items: [{ ...CARD, status: 'ACTIVE' }], total: 1 };
    writes.replace.mockResolvedValue({
      id: 'g2',
      cardNumber: 'GC-0002',
      pin: '4321',
      balance: 20,
      replacedId: 'g1',
      replacedCardNumber: 'GC-0001',
    });
    renderPage('/?record=g1');
    expect(screen.queryByRole('button', { name: 'Cancel card' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Replace card' }));
    const sheet = screen.getByRole('dialog', { name: 'Replace GC-0001' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Stolen' }));
    await act(async () => {
      fireEvent.click(within(sheet).getByRole('button', { name: 'Replace card' }));
    });
    expect(writes.replace).toHaveBeenCalledWith('g1', 'stolen');
    const reveal = screen.getByRole('dialog', { name: 'Replacement card' });
    expect(reveal.textContent).toContain('GC-0002');
    expect(reveal.textContent).toContain('4321');
    expect(search()).toBe('?record=g2');
  });

  it('keeps the replace sheet open with the server’s refusal', async () => {
    list.data = { items: [{ ...CARD, status: 'ACTIVE' }], total: 1 };
    writes.replace.mockRejectedValue(
      Object.assign(new Error('Only a manager can replace a gift card.'), { status: 403 }),
    );
    renderPage('/?record=g1');
    fireEvent.click(screen.getByRole('button', { name: 'Replace card' }));
    const sheet = screen.getByRole('dialog', { name: 'Replace GC-0001' });
    await act(async () => {
      fireEvent.click(within(sheet).getByRole('button', { name: 'Replace card' }));
    });
    expect(within(sheet).getByText('Only a manager can replace a gift card.')).toBeTruthy();
    expect(screen.queryByRole('dialog', { name: 'Replacement card' })).toBeNull();
  });

  it('opens the issue sheet with n', () => {
    list.data = { items: [CARD], total: 1 };
    renderPage();
    fireEvent.keyDown(document.body, { key: 'n' });
    expect(screen.getByRole('dialog', { name: 'Issue a gift card' })).toBeTruthy();
  });

  it('raises a card that could not be opened, with a way to dismiss it', () => {
    list.data = { items: [CARD], total: 1 };
    opened.error = 'Gone';
    renderPage('/?record=gx');
    const alert = screen
      .getAllByRole('alert')
      .find((node) => node.textContent?.includes('Could not load that card.'));
    expect(alert?.textContent).toContain('Gone');
    fireEvent.click(within(alert as HTMLElement).getByRole('button', { name: 'Dismiss' }));
    expect(search()).toBe('');
  });

  it('renders — and Unavailable instead of $0.00 when a card balance is missing', () => {
    list.data = {
      items: [{ ...CARD, balance: null, initial_balance: null }],
      total: 1,
    };
    renderPage();
    const table = screen.getByRole('table', { name: 'Gift cards' });
    expect(within(table).queryByText('$0.00')).toBeNull();
    const row = within(table).getAllByRole('row')[1];
    expect(row?.textContent).toContain('—');
    fireEvent.click(screen.getByRole('button', { name: 'Cards' }));
    const cardsList = screen.getByRole('list', { name: 'Gift cards' });
    expect(within(cardsList).getByText('Unavailable')).toBeTruthy();
    expect(within(cardsList).queryByText('$0.00')).toBeNull();
  });
});
