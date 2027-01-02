// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () => new Map([['c1', 'Ada']]),
}));

import { ActivityPanel } from './LedgerPanels';

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

const STATE = { error: null, loading: false, onRetry: vi.fn() };
const at = new Date(Date.now() - 3_600_000).toISOString();
const ROWS = [
  {
    id: 'v1',
    customer_id: 'c1',
    transaction_type: 'VOID',
    reference_type: 'SALE',
    points: -50,
    created_at: at,
  },
  {
    id: 't1',
    customer_id: 'c1',
    transaction_type: 'VOID',
    reference_type: 'CORRECTION',
    points: -20,
    created_at: at,
  },
  {
    id: 'e1',
    customer_id: 'c1',
    transaction_type: 'EARN',
    reference_type: 'SALE',
    points: 50,
    created_at: at,
  },
];

function panel(rows = ROWS) {
  render(
    <MemoryRouter>
      <ActivityPanel rows={rows} state={STATE} windowLabel="Last 30 days" />
    </MemoryRouter>,
  );
}

const entries = () =>
  [...screen.getByRole('list', { name: 'Latest ledger entries' }).querySelectorAll('li')].map(
    (li) => li.textContent ?? '',
  );

describe('ActivityPanel', () => {
  it('hides the VOID rows of voided sales and keeps points taken back by hand', () => {
    panel();
    expect(entries()).toHaveLength(3);
    expect(entries()[0]).toContain('Voided');
    expect(entries()[1]).toContain('Taken back');

    fireEvent.click(screen.getByRole('switch', { name: 'Show voided sales' }));
    expect(entries()).toHaveLength(2);
    expect(entries().some((text) => text.includes('Voided'))).toBe(false);
    expect(entries()[0]).toContain('Taken back');
    expect(entries()[0]).toContain('−20');
  });

  it('offers to show voided sales when they are all the window holds', () => {
    panel([ROWS[0] as (typeof ROWS)[number]]);
    fireEvent.click(screen.getByRole('switch', { name: 'Show voided sales' }));
    expect(screen.getByText('Only voided sales in this window')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show voided sales' }));
    expect(entries()).toHaveLength(1);
  });

  it('uses distinct keys even when rows omit id', () => {
    const errorSpy = vi.spyOn(console, 'error').mockImplementation(() => undefined);
    panel([
      {
        customer_id: 'c1',
        transaction_type: 'EARN',
        reference_type: 'SALE',
        points: 10,
        created_at: at,
      },
      {
        customer_id: 'c1',
        transaction_type: 'EARN',
        reference_type: 'SALE',
        points: 20,
        created_at: at,
      },
    ]);
    expect(entries()).toHaveLength(2);
    expect(errorSpy.mock.calls.flat().join(' ')).not.toContain('same key');
    errorSpy.mockRestore();
  });
});
