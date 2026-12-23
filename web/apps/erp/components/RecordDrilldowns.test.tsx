// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { FileTextIcon } from 'lucide-react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { erpRequest, listEntities } from '@erp-platform/api/client';
import { EntityRevisionsPanel } from './EntityRevisions';
import { RelatedRecords } from './RelatedRecords';
import { EntitySmartButtons } from './SmartButtonsBar';

vi.mock('@erp-platform/api/client', async (original) => ({
  ...(await original<typeof import('@erp-platform/api/client')>()),
  erpRequest: vi.fn(),
  listEntities: vi.fn(),
}));
vi.mock('./ErpRegistry', () => ({
  useRelatedSurfaces: (entity: string) =>
    entity === 'Customer'
      ? [
          {
            module: { title: 'Sales', id: 'sales', category: 'Sales', icon: FileTextIcon },
            surface: {
              title: 'Orders',
              id: 'orders',
              entity: 'SalesOrder',
              statusTabs: ['draft'],
              baseFilter: { active: true },
            },
            field: { key: 'customer_id', label: 'Customer' },
          },
        ]
      : [],
}));

afterEach(() => {
  cleanup();
  resetErpResourcesForTests();
  vi.resetAllMocks();
});

describe('Record drilldowns', () => {
  it('only loads revisions on demand, recovers in place and compares one change at a time', async () => {
    vi.mocked(erpRequest)
      .mockRejectedValueOnce(new Error('Offline'))
      .mockResolvedValueOnce({
        items: [
          {
            id: 'old',
            created_at: '2026-01-01',
            changed_fields: ['name'],
            previous_data: { name: 'A' },
            new_data: { name: 'B' },
          },
          {
            id: 'new',
            created_at: '2026-02-01',
            changed_fields: ['status'],
            previous_data: { status: 'pending' },
            new_data: { status: 'approved' },
          },
        ],
      });
    render(<EntityRevisionsPanel entity="Customer" recordId="a/b" />);
    const toggle = screen.getByRole('button', { name: 'Revision history' });
    expect(erpRequest).not.toHaveBeenCalled();
    fireEvent.click(toggle);
    expect((await screen.findByRole('alert')).textContent).toContain('Offline');
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    const latest = await screen.findByRole('button', { name: 'View changes for revision 2' });
    expect(document.activeElement).toBe(toggle);
    expect(vi.mocked(erpRequest).mock.calls[0]?.[0]).toContain('Customer/a%2Fb/revisions');
    fireEvent.click(latest);
    expect(latest.getAttribute('aria-expanded')).toBe('true');
    expect(screen.getByText('Before')).toBeTruthy();
    expect(screen.getByText('After')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'View changes for revision 1' }));
    expect(latest.getAttribute('aria-expanded')).toBe('false');
    expect(screen.getAllByText('Before')).toHaveLength(1);
  });

  it('distinguishes an empty history from an error', async () => {
    vi.mocked(erpRequest).mockResolvedValueOnce({ items: [] });
    render(<EntityRevisionsPanel entity="Customer" recordId="a" />);
    fireEvent.click(screen.getByRole('button', { name: 'Revision history' }));
    expect(await screen.findByText('No saved revisions yet.')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('shares count reads and preserves record filters when retrying a failed count', async () => {
    vi.mocked(listEntities).mockRejectedValueOnce(new Error('Offline')).mockResolvedValueOnce({
      items: [],
      total: 7,
      page: 1,
      size: 1,
      hasMore: true,
    });
    render(
      <MemoryRouter>
        <EntitySmartButtons entity="Customer" id="C&1" />
        <RelatedRecords entity="Customer" id="C&1" />
      </MemoryRouter>,
    );
    const retry = await screen.findByRole('button', { name: 'Retry Orders count' });
    expect(listEntities).toHaveBeenCalledTimes(1);
    fireEvent.click(retry);
    const related = screen.getByRole('region', { name: 'Related records' });
    const link = within(related).getByRole('link');
    expect(await within(link).findByText('7')).toBeTruthy();
    expect(document.activeElement).toBe(link);
    expect(screen.getAllByText('7')).toHaveLength(2);
    expect(link.getAttribute('href')).toContain('f.customer_id=C%261&status=all');
    expect(listEntities).toHaveBeenLastCalledWith(
      'SalesOrder',
      expect.objectContaining({ filter: { active: true, customer_id: 'C&1' } }),
    );
  });
});
