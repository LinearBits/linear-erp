/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { dayShortLabel } from '@erp/kit/days';
import { filterableFields, readFilters } from '@erp/kit/entityViews';
import { formatDate } from '@erp/kit/format';
import type { QuoteGroup } from '../lib/procurement';
import purchasing from '../module';
import { FlowStages } from './FlowStages';
import { LatestDeliveries, QuotesToAward, TopSuppliers } from './HubPanels';

const mocks = vi.hoisted(() => ({ callErpFunction: vi.fn() }));

vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.callErpFunction }));
vi.mock('@erp-platform/api/useErpResource', () => ({ invalidateErpResources: vi.fn() }));

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const GROUP: QuoteGroup = {
  rfqId: 'r1',
  cheapestId: 'q1',
  quotes: [{ id: 'q1', rfq_id: 'r1', supplier_name: 'Acme', total_amount: 500, currency: 'USD' }],
};

function quotesPanel(groups: readonly QuoteGroup[]) {
  return (
    <MemoryRouter>
      <QuotesToAward
        groups={groups}
        rfqs={undefined}
        loaded
        error={null}
        onRetry={vi.fn()}
        currency="USD"
        canAward
        canSeeRfqs
      />
    </MemoryRouter>
  );
}

/** The filters the quotations list applies when opened at `href`. */
function quotationFilters(href: string | null) {
  const quotations = purchasing.entities?.find((surface) => surface.id === 'quotations');
  const url = new URL(href ?? '', 'https://erp.test');
  expect(url.pathname).toBe('/erp/purchasing/quotations');
  return readFilters(url.searchParams, quotations ? filterableFields(quotations) : []);
}

describe('hub panels', () => {
  it('opens the quotations list on the quotes still to award', () => {
    render(
      <MemoryRouter>
        <FlowStages counts={{ rfqs: 1, quotes: 2, inProgress: 3, incoming: 4, received: 5 }} />
      </MemoryRouter>,
    );
    const stage = screen.getByRole('link', { name: /Quotes to review/ });
    expect(quotationFilters(stage.getAttribute('href'))).toEqual({ status: 'received' });
    cleanup();
    render(quotesPanel([GROUP]));
    const all = screen.getByRole('link', { name: 'All quotations' });
    expect(quotationFilters(all.getAttribute('href'))).toEqual({ status: 'received' });
  });

  it('shows the section failure card when the receipts do not load', () => {
    const onRetry = vi.fn();
    render(
      <MemoryRouter>
        <LatestDeliveries
          receipts={undefined}
          error="Timed out"
          onRetry={onRetry}
          currency="USD"
          canReceive
        />
      </MemoryRouter>,
    );
    const alert = screen.getByRole('alert');
    expect(alert.contains(screen.getByText('Could not load receipts.'))).toBe(true);
    expect(alert.textContent).toContain('Timed out');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(onRetry).toHaveBeenCalledOnce();
  });

  it('dates a delivery by the viewer’s own day without its year, as a compact card line', () => {
    render(
      <MemoryRouter>
        <LatestDeliveries
          receipts={[
            {
              id: 'gr-1',
              receipt_number: 'GR-1',
              supplier_name: 'Acme',
              received_at: '2026-11-30T23:30:00Z',
            },
          ]}
          error={null}
          onRetry={vi.fn()}
          currency="USD"
          canReceive
        />
      </MemoryRouter>,
    );
    const day = formatDate('2026-11-30T23:30:00Z', { year: false });
    expect(day).not.toContain('2026');
    expect(screen.getByText(`Acme · ${day}`)).toBeTruthy();
  });

  it('dates a supplier’s last order by its calendar day, without the year', () => {
    render(
      <MemoryRouter>
        <TopSuppliers
          top={[
            { supplierId: 's1', total: 500, orders: 2, lastOrdered: '2026-11-24T23:30:00Z' },
            { supplierId: 's2', total: 100, orders: 1, lastOrdered: '' },
          ]}
          supplierName={(id) => (id === 's1' ? 'Acme' : 'Zenith')}
          loaded
          error={null}
          onRetry={vi.fn()}
          sampleNote={undefined}
          currency="USD"
        />
      </MemoryRouter>,
    );
    const acme = screen.getByRole('link', { name: /Acme/ });
    const last = acme.querySelector('time');
    expect(last?.getAttribute('dateTime')).toBe('2026-11-24');
    expect(last?.textContent).toBe(dayShortLabel('2026-11-24'));
    expect(last?.getAttribute('title')).toContain('2026');
    const zenith = screen.getByRole('link', { name: /Zenith/ });
    expect(zenith.querySelector('time')).toBeNull();
    expect(zenith.textContent).toContain('1 order · last —');
  });

  it('shows the section failure card when the latest orders do not load', () => {
    render(
      <MemoryRouter>
        <TopSuppliers
          top={[]}
          supplierName={() => undefined}
          loaded={false}
          error="Timed out"
          onRetry={vi.fn()}
          sampleNote={undefined}
          currency="USD"
        />
      </MemoryRouter>,
    );
    expect(
      screen.getByRole('alert').contains(screen.getByText('Could not load the latest orders.')),
    ).toBe(true);
  });

  it('awards in place and keeps focus in the list once the awarded quote is gone', async () => {
    mocks.callErpFunction.mockResolvedValueOnce({ order_number: 'PO-7' });
    const view = render(quotesPanel([GROUP]));
    const award = screen.getByRole('button', { name: 'Award to Acme' });
    award.focus();
    fireEvent.click(award);
    const confirm = within(screen.getByRole('alertdialog')).getByRole('button', {
      name: 'Award and raise order',
    });
    expect(confirm.getAttribute('data-variant')).toBe('primary');
    fireEvent.click(confirm);
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
    expect(mocks.callErpFunction).toHaveBeenCalledWith('awardRfq', {
      rfq_id: 'r1',
      quotation_id: 'q1',
    });
    view.rerender(quotesPanel([]));
    await waitFor(() => expect(document.activeElement).not.toBe(document.body));
    expect(document.activeElement?.textContent).toContain('No quotes waiting');
  });
});
