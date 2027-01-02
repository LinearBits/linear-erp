// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DepositsWaiting } from './DepositsWaiting';

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: () => ({
    data: {
      items: [
        {
          id: 'res-1',
          customer_id: 'cu-1',
          deposit_status: 'due',
          deposit_amount: 75,
          party_size: 4,
          reservation_time: '2026-12-20T19:00:00Z',
        },
      ],
      total: 1,
    },
    loading: false,
    error: null,
    reload: vi.fn(),
  }),
}));

vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'USD',
}));

vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () => new Map([['cu-1', 'Nadia Khan']]),
}));

vi.mock('./DepositPanel', () => ({
  DepositPanel: () => <div data-testid="deposit-panel" />,
}));

afterEach(() => {
  cleanup();
});

describe('DepositsWaiting', () => {
  it('resolves customer names via useRefLabels when row name is absent', () => {
    render(<DepositsWaiting onChanged={vi.fn()} />);
    expect(screen.getByText('Nadia Khan')).toBeTruthy();
  });
});
