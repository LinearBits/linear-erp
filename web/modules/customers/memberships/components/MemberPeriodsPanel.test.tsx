// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const read = vi.hoisted(() => ({
  data: undefined as unknown,
  error: null as string | null,
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ ...read, lastError: null, loading: false }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));

import MemberPeriodsPanel from './MemberPeriodsPanel';

afterEach(() => {
  cleanup();
  read.data = undefined;
  read.error = null;
});

const show = () =>
  render(
    <MemoryRouter>
      <MemberPeriodsPanel
        entity="Member"
        recordId="m1"
        record={{ id: 'm1' }}
        onChanged={() => undefined}
      />
    </MemoryRouter>,
  );

const period = {
  member_id: 'm1',
  period_id: 'p1',
  starts_on: '2027-01-01',
  ends_on: '2027-12-31',
  price: 120,
  currency: 'USD',
  tier_name: 'Gold',
  invoice_id: 'i1',
  invoice_number: 'INV-9',
  started: true,
  reversed: false,
};

describe('MemberPeriodsPanel', () => {
  it('lists each paid period with its invoice, and says what became of it', () => {
    read.data = {
      periods: [
        { ...period, period_id: 'p3', started: false },
        { ...period, period_id: 'p2', reversed: true },
        period,
      ],
    };
    show();
    const links = screen.getAllByRole('link', { name: 'Invoice INV-9' });
    expect(links).toHaveLength(3);
    expect(links[0]?.getAttribute('href')).toContain('/sales/invoices?record=i1');
    expect(screen.getByText('Starts when its invoice is issued')).toBeTruthy();
    expect(screen.getByText('Taken back with its invoice')).toBeTruthy();
  });

  it('says so when nothing was sold, and offers another try when it could not be read', () => {
    read.data = { periods: [] };
    show();
    expect(screen.getByText('Nothing sold yet')).toBeTruthy();
    cleanup();
    read.data = undefined;
    read.error = 'The server is away.';
    show();
    fireEvent.click(screen.getByRole('button', { name: /again|retry/i }));
    expect(read.reload).toHaveBeenCalled();
  });
});
