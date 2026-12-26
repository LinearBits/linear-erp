/**
 * @vitest-environment happy-dom
 */
import { act, cleanup, render, renderHook, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { listEntities, type EntityPage } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
} from '@erp-platform/api/useErpResource';
import { ArchivedOnlyEmpty, FirstVisitOrArchived, withArchivedShown } from './ArchivedOnlyEmpty';
import { useArchivedOnly } from './useArchivedOnly';

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(),
}));

const page = (total: number): EntityPage => ({
  items: [],
  total,
  page: 1,
  size: 1,
  hasMore: false,
});

beforeEach(() => {
  vi.clearAllMocks();
  resetErpResourcesForTests();
});
afterEach(cleanup);

describe('useArchivedOnly', () => {
  it('asks nothing while the list has rows', () => {
    const { result } = renderHook(() => useArchivedOnly('Product', false));
    expect(listEntities).not.toHaveBeenCalled();
    expect(result.current).toEqual({ neverUsed: false, allArchived: false, checking: false });
  });

  it('holds an empty list until it knows, then says nothing was ever added', async () => {
    let answer: (value: EntityPage) => void = () => undefined;
    vi.mocked(listEntities).mockImplementation(
      () =>
        new Promise<EntityPage>((resolve) => {
          answer = resolve;
        }),
    );
    const { result } = renderHook(() => useArchivedOnly('Product', true));
    expect(result.current).toEqual({ neverUsed: false, allArchived: false, checking: true });
    await waitFor(() => expect(listEntities).toHaveBeenCalled());
    await act(async () => answer(page(0)));
    await waitFor(() =>
      expect(result.current).toEqual({ neverUsed: true, allArchived: false, checking: false }),
    );
  });

  it('counts the archived records with the list’s own fixed filter', async () => {
    vi.mocked(listEntities).mockResolvedValue(page(4));
    const { result } = renderHook(() =>
      useArchivedOnly('Ticket', true, { scope: 'desk', filter: { kind: 'case' } }),
    );
    await waitFor(() => expect(result.current.allArchived).toBe(true));
    expect(result.current).toEqual({ neverUsed: false, allArchived: true, checking: false });
    expect(listEntities).toHaveBeenCalledWith(
      'Ticket',
      expect.objectContaining({
        size: 1,
        fields: ['id'],
        filter: { kind: 'case', include_archived: true },
      }),
    );
  });

  it('claims neither when the count cannot be read', async () => {
    vi.mocked(listEntities).mockRejectedValue(new ErpApiError('No access', 403));
    const { result } = renderHook(() => useArchivedOnly('Product', true));
    await waitFor(() => expect(result.current.checking).toBe(false));
    expect(result.current).toEqual({ neverUsed: false, allArchived: false, checking: false });
  });

  it('asks again after a write to the entity', async () => {
    vi.mocked(listEntities).mockResolvedValueOnce(page(2)).mockResolvedValue(page(0));
    const { result } = renderHook(() => useArchivedOnly('Product', true, { scope: 'hub' }));
    await waitFor(() => expect(result.current.allArchived).toBe(true));
    act(() => invalidateErpResources('entity:Product:'));
    await waitFor(() => expect(result.current.neverUsed).toBe(true));
    expect(listEntities).toHaveBeenCalledTimes(2);
  });
});

describe('ArchivedOnlyEmpty', () => {
  it('leads to the list that shows the archived records', () => {
    render(
      <MemoryRouter>
        <ArchivedOnlyEmpty plural="products" to={withArchivedShown('/erp/catalog/products')} />
      </MemoryRouter>,
    );
    expect(screen.getByRole('heading', { name: 'All products are archived' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Show archived' }).getAttribute('href')).toBe(
      '/erp/catalog/products?archived=1',
    );
  });

  it('shows them in place when the page can', () => {
    const onShow = vi.fn();
    render(<ArchivedOnlyEmpty plural="tasks" onShow={onShow} />);
    screen.getByRole('button', { name: 'Show archived' }).click();
    expect(onShow).toHaveBeenCalledOnce();
  });

  it('only says where they went when there is no list to open', () => {
    render(<ArchivedOnlyEmpty plural="budgets" />);
    expect(screen.getByText('Archived budgets stay out of this page.')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Show archived' })).toBeNull();
    expect(withArchivedShown('/erp/support/queue?kind=cases')).toBe(
      '/erp/support/queue?kind=cases&archived=1',
    );
  });
});

describe('FirstVisitOrArchived', () => {
  const show = (listPath?: string) =>
    render(
      <MemoryRouter>
        <FirstVisitOrArchived
          entity="Coupon"
          scope="usage"
          plural="coupons"
          listPath={listPath}
          action={<a href="/new">New coupon</a>}
        >
          <p>Add your first coupon</p>
        </FirstVisitOrArchived>
      </MemoryRouter>,
    );

  it('offers a first record only once it knows none was ever added', async () => {
    let answer: (value: EntityPage) => void = () => undefined;
    vi.mocked(listEntities).mockImplementation(
      () =>
        new Promise<EntityPage>((resolve) => {
          answer = resolve;
        }),
    );
    show('/erp/sales/coupons');
    expect(screen.queryByText('Add your first coupon')).toBeNull();
    expect(screen.queryByText('All coupons are archived')).toBeNull();
    await waitFor(() => expect(listEntities).toHaveBeenCalled());
    await act(async () => answer(page(0)));
    expect(await screen.findByText('Add your first coupon')).toBeTruthy();
  });

  it('says every record is archived, with the list that shows them and the New button', async () => {
    vi.mocked(listEntities).mockResolvedValue(page(3));
    show('/erp/sales/coupons');
    expect(await screen.findByRole('heading', { name: 'All coupons are archived' })).toBeTruthy();
    expect(screen.queryByText('Add your first coupon')).toBeNull();
    expect(screen.getByRole('link', { name: 'Show archived' }).getAttribute('href')).toBe(
      '/erp/sales/coupons?archived=1',
    );
    expect(screen.getByRole('link', { name: 'New coupon' })).toBeTruthy();
  });

  it('has no button when the viewer has no list to open', async () => {
    vi.mocked(listEntities).mockResolvedValue(page(3));
    show();
    expect(await screen.findByText('Archived coupons stay out of this page.')).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Show archived' })).toBeNull();
  });

  it('falls back to the first-visit card when the question fails', async () => {
    vi.mocked(listEntities).mockRejectedValue(new ErpApiError(403, 'No access'));
    show('/erp/sales/coupons');
    expect(await screen.findByText('Add your first coupon')).toBeTruthy();
  });
});
