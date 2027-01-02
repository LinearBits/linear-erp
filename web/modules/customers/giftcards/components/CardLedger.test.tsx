// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const ledger = vi.hoisted(() => ({
  rows: [] as Record<string, unknown>[],
  cards: {} as Record<string, string>,
  truncated: false,
}));

vi.mock('../lib/giftCardsApi', () => ({
  useCardLedger: () => ({
    data: { rows: ledger.rows, cards: ledger.cards, truncated: ledger.truncated },
    error: null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
  }),
}));

import { CardLedger } from './CardLedger';

afterEach(() => {
  cleanup();
  ledger.rows = [];
  ledger.cards = {};
  ledger.truncated = false;
});

function renderLedger() {
  render(
    <MemoryRouter>
      <CardLedger cardId="g1" currency="USD" />
    </MemoryRouter>,
  );
}

const total = (label: string) =>
  within(screen.getByLabelText('Ledger totals')).getByText(label).parentElement?.querySelector('dd')
    ?.textContent;

describe('CardLedger', () => {
  it('totals every entry and lists the newest 50', () => {
    ledger.rows = [
      ...Array.from({ length: 60 }, (_, i) => ({
        id: `r${i}`,
        transaction_type: 'REDEEM',
        amount: -1,
        balance_after: 100 - i,
      })),
      { id: 'issue', transaction_type: 'ISSUE', amount: 100, balance_after: 100 },
    ];
    renderLedger();
    expect(total('Put on')).toBe('$100.00');
    expect(total('Spent')).toBe('$60.00');
    const table = screen.getByRole('table', { name: 'Ledger entries' });
    expect(table.querySelectorAll('tbody tr')).toHaveLength(50);
    expect(screen.getByText(/newest 50 of 61 entries/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show older entries' }));
    expect(table.querySelectorAll('tbody tr')).toHaveLength(61);
    expect(screen.queryByRole('button', { name: 'Show older entries' })).toBeNull();
  });

  it('filters across the whole card while preserving lifetime totals', () => {
    ledger.rows = [
      { id: 'r1', transaction_type: 'REDEEM', amount: -10, description: 'Counter sale' },
      { id: 'r2', transaction_type: 'ISSUE', amount: 25, description: 'Counter issue' },
      { id: 'r3', transaction_type: 'REDEEM', amount: -3, description: 'Online sale' },
    ];
    renderLedger();
    fireEvent.change(screen.getByRole('combobox', { name: 'Transaction type' }), {
      target: { value: 'REDEEM' },
    });
    const search = screen.getByRole('searchbox', { name: 'Find a ledger entry' });
    fireEvent.change(search, { target: { value: 'counter' } });
    const table = screen.getByRole('table', { name: 'Ledger entries' });
    expect(table.querySelectorAll('tbody tr')).toHaveLength(1);
    expect(table.textContent).toContain('Counter sale');
    expect(total('Spent')).toBe('$13.00');
    const download = screen.getByRole('button', { name: /Download statement/ });
    expect(download).toHaveProperty('disabled', false);
    fireEvent.change(search, { target: { value: 'missing' } });
    expect(download).toHaveProperty('disabled', true);
  });

  it('shows value taken to income at expiry as its own entry and total', () => {
    ledger.rows = [
      {
        id: 'b1',
        transaction_type: 'BREAKAGE',
        amount: -25,
        balance_after: 0,
        reference_type: 'BREAKAGE',
        reference_id: 'b1',
        description: 'Expired: unused balance recognized as income',
      },
      { id: 'issue', transaction_type: 'ISSUE', amount: 25, balance_after: 25 },
    ];
    renderLedger();
    expect(total('Expired, taken to income')).toBe('$25.00');
    const table = screen.getByRole('table', { name: 'Ledger entries' });
    expect(table.textContent).toContain('Expired balance taken to income');
    expect(table.textContent).toContain('Expired: unused balance recognized as income');
  });

  it('links a sale’s entry to the sale from its reference, and a replacement to the other card', () => {
    ledger.rows = [
      {
        id: 'charge',
        transaction_type: 'REDEEM',
        amount: -5,
        reference_type: 'SALE',
        reference_id: 's7:g1',
      },
      {
        id: 'moved',
        transaction_type: 'VOID',
        amount: -15,
        reference_type: 'CARD_REPLACEMENT',
        reference_id: 'g2',
      },
      {
        id: 'from',
        transaction_type: 'ISSUE',
        amount: 20,
        reference_type: 'CARD_REPLACEMENT',
        reference_id: 'g0',
      },
    ];
    ledger.cards = { g2: 'GC-0002' };
    renderLedger();
    expect(screen.getByRole('link', { name: 'Open the sale' }).getAttribute('href')).toBe(
      '/erp/pos/sales?record=s7',
    );
    expect(
      screen.getByRole('link', { name: 'Replaced by card GC-0002' }).getAttribute('href'),
    ).toBe('/erp/giftcards?record=g2');
    expect(screen.getByRole('link', { name: 'Replaces an earlier card' })).toBeTruthy();
  });

  it('finds entries by reference_id and warns when the ledger is truncated', () => {
    ledger.truncated = true;
    ledger.rows = [
      {
        id: 'top1',
        transaction_type: 'LOAD',
        amount: 15,
        reference_type: 'MANUAL_TOPUP',
        reference_id: 'ui-topup-987',
      },
      { id: 'issue', transaction_type: 'ISSUE', amount: 25 },
    ];
    renderLedger();
    expect(screen.getByText('Ledger entries are incomplete')).toBeTruthy();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a ledger entry' }), {
      target: { value: 'ui-topup-987' },
    });
    expect(
      screen.getByRole('table', { name: 'Ledger entries' }).querySelectorAll('tbody tr'),
    ).toHaveLength(1);
  });
});
