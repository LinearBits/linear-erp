/** @vitest-environment happy-dom */
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { EntityPage } from '@erp-platform/api/client';
import type { ErpResource } from '@erp-platform/api/useErpResource';
import { PortalTable } from './PortalTable';

function resource(partial: Partial<ErpResource<EntityPage>>): ErpResource<EntityPage> {
  return {
    data: undefined,
    error: null,
    errorStatus: null,
    loading: false,
    reload: vi.fn(),
    ...partial,
  };
}

const pageOf = (items: EntityPage['items'], total: number): EntityPage => ({
  items,
  total,
  page: 1,
  size: 50,
  hasMore: total > items.length,
});

function renderTable(read: ErpResource<EntityPage>) {
  render(
    <MemoryRouter>
      <PortalTable
        title="Invoices & balance due"
        label="Invoices"
        resource={read}
        columns={[
          { key: 'invoice_number', header: 'Invoice', render: (r) => String(r['invoice_number']) },
        ]}
        empty={{ icon: null, title: 'No invoices issued yet' }}
        moreTo="/erp/customers/profile?id=c1&tab=invoices"
      />
    </MemoryRouter>,
  );
}

afterEach(cleanup);

describe('PortalTable', () => {
  it('replaces the table with the failure card when nothing was read', () => {
    const read = resource({ error: 'Network down' });
    renderTable(read);
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load invoices.');
    expect(alert.textContent).toContain('Network down');
    expect(screen.queryByRole('table')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(read.reload).toHaveBeenCalled();
  });

  it('keeps the rows already read beside a failed reload, without taking focus', () => {
    const read = resource({
      error: 'Network down',
      data: pageOf([{ id: 'i1', invoice_number: 'INV-1' }], 1),
    });
    renderTable(read);
    const notice = screen.getByText('Could not load invoices. Network down');
    expect(notice.closest('[role="status"]')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(notice.contains(document.activeElement)).toBe(false);
    expect(screen.getByRole('table', { name: 'Invoices' }).textContent).toContain('INV-1');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(read.reload).toHaveBeenCalled();
  });

  it('says how many of the total it shows and links to the full list', () => {
    renderTable(resource({ data: pageOf([{ id: 'i1', invoice_number: 'INV-1' }], 1340) }));
    expect(screen.getByText(/Showing the latest 1 of 1,340\./)).toBeTruthy();
    expect(screen.getByRole('link', { name: 'See all in Customer 360' }).getAttribute('href')).toBe(
      '/erp/customers/profile?id=c1&tab=invoices',
    );
  });
});
