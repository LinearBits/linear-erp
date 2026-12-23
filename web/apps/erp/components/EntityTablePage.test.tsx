/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { FileTextIcon } from 'lucide-react';
import { Link, MemoryRouter, useNavigate } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineEntitySurface } from '@linearbits/sdk';
import { erpRequest, fetchEntitiesById, getEntity, listEntities } from '@erp-platform/api/client';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { resetErpResourcesForTests } from '@erp-platform/api/useErpResource';
import { EntityTablePage } from './EntityTablePage';

const ORDERS = Array.from({ length: 30 }, (_, index) => ({
  id: `o${index + 1}`,
  name: `Order ${index + 1}`,
  status: index === 0 ? 'historical' : 'open',
  customer_id: `c${index + 1}`,
}));

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  listEntities: vi.fn(
    async (_entity: string, { page = 1, size = 25 }: { page?: number; size?: number } = {}) => ({
      items: ORDERS.slice((page - 1) * size, page * size),
      total: ORDERS.length,
      page,
      size,
      hasMore: page * size < ORDERS.length,
    }),
  ),
  getEntityLifecycle: vi.fn(async () => ({ can_delete: true, archivable: false })),
  erpRequest: vi.fn(),
  getEntity: vi.fn(async (_entity: string, id: string) => ORDERS.find((row) => row.id === id)),
  fetchEntitiesById: vi.fn(async (_entity: string, ids: string[]) =>
    ids.map((id) => ({ id, name: `Customer ${id.slice(1)}` })),
  ),
}));

const fields = [{ key: 'name', label: 'Name', type: 'text' as const, column: true }];
const deletable = defineEntitySurface({
  id: 'orders',
  entity: 'SalesOrder',
  title: 'Orders',
  noun: 'Order',
  resource: 'sales_orders',
  titleField: 'name',
  allowDelete: true,
  fields,
});
const readOnly = defineEntitySurface({ ...deletable, allowDelete: false });
const boardSurface = defineEntitySurface({
  ...deletable,
  fields: [
    ...fields,
    {
      key: 'status',
      label: 'Status',
      type: 'enum',
      options: [
        { value: 'open', label: 'Open' },
        { value: 'closed', label: 'Closed' },
      ],
    },
    { key: 'customer_id', label: 'Customer', type: 'ref', refEntity: 'Customer', column: true },
  ],
});

function HistoryLinks() {
  const navigate = useNavigate();
  return (
    <>
      <Link to="?record=o1">First record link</Link>
      <Link to="?record=o2">Second record link</Link>
      <button tabIndex={0} type="button" onClick={() => void navigate(-1)}>
        Back in history
      </button>
      <button tabIndex={0} type="button" onClick={() => void navigate(1)}>
        Forward in history
      </button>
    </>
  );
}

function renderPage(surface = deletable, initial = '/') {
  return render(
    <MemoryRouter initialEntries={[initial]}>
      <a href="#elsewhere">Elsewhere</a>
      <HistoryLinks />
      <EntityTablePage surface={surface} moduleTitle="Sales" icon={FileTextIcon} />
    </MemoryRouter>,
  );
}

const press = (key: string, target: Element = document.body) =>
  fireEvent.keyDown(target, { key, shiftKey: key === 'X' });
const ticks = () => screen.getAllByRole('checkbox', { name: 'Tick this row' });
const bulkBar = () => screen.queryByRole('toolbar', { name: /^Bulk actions for/ });

beforeEach(() => {
  vi.clearAllMocks();
  window.localStorage.clear();
  resetAccountSessionForTests();
  resetAccountCloudStorageForTests();
  resetErpResourcesForTests();
});

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe('EntityTablePage keys', () => {
  it('clears a committed record query with a visible control and returns focus to search', async () => {
    renderPage(deletable, '/?q=order');
    const search = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Search Orders' });
    expect(search.value).toBe('order');
    fireEvent.click(screen.getByRole('button', { name: 'Clear record search' }));
    expect(search.value).toBe('');
    expect(document.activeElement).toBe(search);
    await waitFor(() =>
      expect(listEntities).toHaveBeenLastCalledWith(
        'SalesOrder',
        expect.objectContaining({ q: '' }),
      ),
    );
  });

  it('jumps directly to a selected row density', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'Row density: Comfortable' }));
    const compact = screen.getByRole<HTMLInputElement>('radio', { name: 'Compact' });
    const spacious = screen.getByRole<HTMLInputElement>('radio', { name: 'Spacious' });
    fireEvent.click(spacious);
    expect(spacious.checked).toBe(true);
    expect(compact.checked).toBe(false);
    expect(screen.getByRole('button', { name: 'Row density: Spacious' })).toBeTruthy();
  });

  it('finds a column without hiding or changing unrelated columns', () => {
    const surface = defineEntitySurface({
      ...deletable,
      fields: [
        ...fields,
        ...['Reference', 'Destination', 'Source', 'Notes', 'Address'].map((label) => ({
          key: label.toLowerCase(),
          label,
          type: 'text' as const,
          column: true as const,
        })),
      ],
    });
    renderPage(surface);
    fireEvent.click(screen.getByRole('button', { name: 'Choose columns' }));
    const search = screen.getByRole('searchbox', { name: 'Find a column' });
    fireEvent.change(search, { target: { value: 'dest' } });
    expect(screen.queryByRole('checkbox', { name: 'Source' })).toBeNull();
    fireEvent.click(screen.getByRole<HTMLInputElement>('checkbox', { name: 'Destination' }));
    fireEvent.change(search, { target: { value: '' } });
    expect(screen.getByRole<HTMLInputElement>('checkbox', { name: 'Destination' }).checked).toBe(
      false,
    );
    expect(screen.getByRole<HTMLInputElement>('checkbox', { name: 'Source' }).checked).toBe(true);
  });

  it('leaves Enter on a focused link to the link once the row cursor is set', async () => {
    renderPage();
    await screen.findByText('Order 1');
    press('j');
    const link = screen.getByRole('link', { name: 'Elsewhere' });
    link.focus();
    const enter = fireEvent.keyDown(link, { key: 'Enter' });
    expect(enter).toBe(true);
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('never ticks with x where the table has no tick column', async () => {
    renderPage(readOnly);
    await screen.findByText('Order 1');
    expect(screen.queryAllByRole('checkbox', { name: 'Tick this row' })).toHaveLength(0);
    press('j');
    press('x');
    expect(bulkBar()).toBeNull();
  });

  it('ticks the cursor row with x, and a range from the last tick with Shift X', async () => {
    renderPage();
    await screen.findByText('Order 1');
    await screen.findAllByRole('checkbox', { name: 'Tick this row' });
    press('j');
    press('x');
    expect(bulkBar()?.getAttribute('aria-label')).toBe('Bulk actions for 1 selected');
    press('j');
    press('j');
    press('X');
    expect(bulkBar()?.getAttribute('aria-label')).toBe('Bulk actions for 3 selected');
  });
});

describe('EntityTablePage locked rows', () => {
  it('reads the fields that mark a built-in row, so its row actions are withheld', async () => {
    renderPage(defineEntitySurface({ ...deletable, lockedWhen: { is_system: true } }));
    await waitFor(() => expect(listEntities).toHaveBeenCalled());
    const options = vi.mocked(listEntities).mock.calls[0]?.[1] as { fields?: readonly string[] };
    expect(options.fields).toContain('is_system');
  });
});

describe('EntityTablePage ticks', () => {
  it('starts a shift-click range only from a tick on the rows now shown', async () => {
    renderPage();
    await screen.findByText('Order 1');
    fireEvent.click((await screen.findAllByRole('checkbox', { name: 'Tick this row' }))[4]!);
    fireEvent.click(screen.getByRole('button', { name: 'Next page' }));
    await screen.findByText('Order 26');
    fireEvent.click(ticks()[1]!, { shiftKey: true });
    const bar = bulkBar();
    expect(bar?.getAttribute('aria-label')).toBe('Bulk actions for 1 selected');
    expect(within(bar!).getByText(/1 order/i)).toBeTruthy();
  });

  it('clears the selection when a search still finds the same row', async () => {
    renderPage();
    await screen.findByText('Order 1');
    fireEvent.click((await screen.findAllByRole('checkbox', { name: 'Tick this row' }))[0]!);
    expect(bulkBar()).toBeTruthy();
    const search = screen.getByRole('searchbox');
    fireEvent.change(search, { target: { value: 'Order 1' } });
    fireEvent.keyDown(search, { key: 'Enter' });
    await screen.findByText('Order 1');
    expect(bulkBar()).toBeNull();
    expect((ticks()[0] as HTMLInputElement).checked).toBe(false);
  });
});

describe('EntityTablePage views', () => {
  it('reviews the active order with resolved fields, keyboard movement and an independent bulk selection', async () => {
    renderPage(boardSurface, '/?view=review');
    const queue = await screen.findByRole('list', { name: 'Orders' });
    const first = within(queue).getByRole('button', { name: /^Order 1\b/ });
    expect(first.getAttribute('aria-pressed')).toBe('true');
    fireEvent.click(within(queue).getByRole('checkbox', { name: 'Tick Order 1' }));
    first.focus();
    fireEvent.keyDown(first, { key: 'ArrowDown' });
    const second = within(queue).getByRole('button', { name: /^Order 2\b/ });
    expect(document.activeElement).toBe(second);
    press('k', second);
    expect(document.activeElement).toBe(first);
    press('j', first);
    expect(document.activeElement).toBe(second);
    const detail = await screen.findByRole('region', { name: 'Order 2' });
    expect(await within(detail).findByText('Customer 2')).toBeTruthy();
    expect(
      (within(queue).getByRole('checkbox', { name: 'Tick Order 1' }) as HTMLInputElement).checked,
    ).toBe(true);
    fireEvent.click(within(detail).getByRole('button', { name: /Open order/i }));
    expect(await screen.findByRole('dialog', { name: 'Order 2' })).toBeTruthy();
  });

  it('makes Review the default for approval records and supports the explicit table URL', async () => {
    const approvals = defineEntitySurface({ ...readOnly, entity: 'ApprovalWorkflow' });
    renderPage(approvals);
    expect(await screen.findByRole('list', { name: 'Orders' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Table layout' }));
    expect(await screen.findByRole('table', { name: 'Orders' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Review layout' }));
    expect(await screen.findByRole('list', { name: 'Orders' })).toBeTruthy();
  });

  it('keeps j, k and Enter tied to the visible record when reviewing', async () => {
    renderPage(readOnly);
    fireEvent.click(screen.getByRole('button', { name: 'Review layout' }));
    await screen.findByRole('list', { name: 'Orders' });
    press('j');
    expect(screen.getByRole('region', { name: 'Order 2' })).toBeTruthy();
    press('k');
    press('Enter');
    expect(await screen.findByRole('dialog', { name: 'Order 1' })).toBeTruthy();
  });

  it('applies search immediately with Enter and clears it with Escape', async () => {
    renderPage();
    await screen.findByText('Order 1');
    const search = screen.getByRole('searchbox');
    fireEvent.change(search, { target: { value: ' Order 2 ' } });
    fireEvent.keyDown(search, { key: 'Enter' });
    await waitFor(() =>
      expect(listEntities).toHaveBeenCalledWith(
        'SalesOrder',
        expect.objectContaining({ q: 'Order 2' }),
      ),
    );
    vi.mocked(listEntities).mockClear();
    fireEvent.keyDown(search, { key: 'Escape' });
    expect((search as HTMLInputElement).value).toBe('');
    await screen.findByText('Order 1');
  });

  it('changes the page size and restarts on the first page', async () => {
    renderPage(deletable, '/?page=2');
    await screen.findByText('Order 26');
    fireEvent.change(screen.getByRole('combobox', { name: 'Rows per page' }), {
      target: { value: '50' },
    });
    await screen.findByText('Order 1');
    expect(screen.getByText('Order 30')).toBeTruthy();
    expect(listEntities).toHaveBeenLastCalledWith(
      'SalesOrder',
      expect.objectContaining({ page: 1, size: 50 }),
    );
  });

  it('changes and closes the detail sheet when history changes the record link', async () => {
    renderPage();
    fireEvent.click(screen.getByRole('link', { name: 'First record link' }));
    await screen.findByRole('dialog', { name: 'Order 1' });
    fireEvent.click(screen.getByRole('link', { name: 'Second record link' }));
    await screen.findByRole('dialog', { name: 'Order 2' });
    fireEvent.click(screen.getByRole('button', { name: 'Back in history' }));
    await screen.findByRole('dialog', { name: 'Order 1' });
    fireEvent.click(screen.getByRole('button', { name: 'Back in history' }));
    expect(screen.queryByRole('dialog')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Forward in history' }));
    await screen.findByRole('dialog', { name: 'Order 1' });
  });

  it('returns to the filtered grid when navigating back from a row opened in the grid', async () => {
    renderPage(deletable, '/?size=50');
    fireEvent.click(await screen.findByText('Order 1'));
    await screen.findByRole('dialog', { name: 'Order 1' });
    fireEvent.click(screen.getByRole('button', { name: 'Back in history' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(
      (screen.getByRole('combobox', { name: 'Rows per page' }) as HTMLSelectElement).value,
    ).toBe('50');
    fireEvent.click(screen.getByRole('button', { name: 'Forward in history' }));
    await screen.findByRole('dialog', { name: 'Order 1' });
  });

  it('consumes a create shortcut and leaves the form closed after cancellation', async () => {
    renderPage(defineEntitySurface({ ...deletable, allowCreate: true }), '/?new=1');
    const dialog = await screen.findByRole('dialog', { name: 'New order' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'New order' })).toBeNull());
  });

  it('offers a retry and no record actions when a detail link cannot be loaded', async () => {
    vi.mocked(getEntity).mockRejectedValueOnce(new Error('Missing order'));
    renderPage(deletable, '/?record=o1');
    const dialog = await screen.findByRole('dialog', { name: 'Order' });
    fireEvent.click(await within(dialog).findByRole('button', { name: 'Try again' }));
    await screen.findByRole('dialog', { name: 'Order 1' });
  });

  it('keeps historical statuses visible and refreshes the board itself', async () => {
    renderPage(boardSurface, '/?view=board');
    await screen.findByRole('button', { name: 'Order 1' });
    expect(screen.getByRole('heading', { name: /other status/i })).toBeTruthy();
    vi.mocked(listEntities).mockClear();
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    await waitFor(() =>
      expect(listEntities).toHaveBeenCalledWith(
        'SalesOrder',
        expect.objectContaining({ size: 200 }),
      ),
    );
  });

  it('does not query a status outside the surface’s fixed filter', async () => {
    const surface = defineEntitySurface({
      ...boardSurface,
      statusTabs: ['open', 'closed'],
      baseFilter: { status: 'open' },
    });
    renderPage(surface, '/?status=closed&view=board');
    await screen.findByRole('button', { name: 'Order 1' });
    fireEvent.click(screen.getByRole('button', { name: 'Table layout' }));
    await screen.findByText('Order 1');
    expect(listEntities).toHaveBeenCalled();
    expect(
      vi.mocked(listEntities).mock.calls.every(([, params]) => params?.filter?.status === 'open'),
    ).toBe(true);
  });

  it('exports additional filtered board pages even when the server uses a smaller page', async () => {
    const objectUrl = vi.spyOn(URL, 'createObjectURL').mockReturnValue('blob:erp');
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    renderPage(boardSurface, '/?view=board');
    await screen.findByRole('button', { name: 'Order 1' });
    vi.mocked(fetchEntitiesById).mockClear();
    vi.mocked(listEntities)
      .mockResolvedValueOnce({ items: [ORDERS[0]!], total: 2, page: 1, size: 1, hasMore: true })
      .mockResolvedValueOnce({ items: [ORDERS[29]!], total: 2, page: 2, size: 1, hasMore: false });
    fireEvent.click(screen.getByRole('button', { name: 'Export orders as CSV' }));
    await waitFor(() => expect(objectUrl).toHaveBeenCalled());
    const blob = objectUrl.mock.calls[0]![0] as Blob;
    const csv = await blob.text();
    expect(csv).toContain('Customer 30');
    expect([...new Uint8Array(await blob.arrayBuffer()).slice(0, 3)]).toEqual([0xef, 0xbb, 0xbf]);
    expect(listEntities).toHaveBeenLastCalledWith(
      'SalesOrder',
      expect.objectContaining({ page: 2, countMode: 'pending' }),
    );
  });

  it('keeps the old rows readable, but not usable, until the next page arrives', async () => {
    renderPage();
    const first = await screen.findByRole('row', { name: /Order 1$/ });
    let arrive: () => void = () => undefined;
    vi.mocked(listEntities).mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          arrive = () =>
            resolve({ items: ORDERS.slice(25), total: 30, page: 2, size: 25, hasMore: false });
        }),
    );
    fireEvent.click(screen.getByRole('button', { name: /Next page/ }));
    await waitFor(() => expect(listEntities).toHaveBeenCalledTimes(2));
    expect(screen.getByText('Order 1')).toBeTruthy();

    fireEvent.click(ticks()[0]!);
    expect(bulkBar()).toBeNull();
    press('j');
    press('Enter');
    fireEvent.contextMenu(first);
    fireEvent.click(screen.getByText('Order 1'));
    expect(screen.queryByRole('menu')).toBeNull();
    expect(screen.queryByRole('dialog')).toBeNull();

    arrive();
    expect(await screen.findByText('Order 30')).toBeTruthy();
    expect(screen.queryByText('Order 1')).toBeNull();
    fireEvent.click(ticks()[0]!);
    expect(bulkBar()).toBeTruthy();
  });

  it("reads the open record's own revision trail", async () => {
    vi.mocked(erpRequest).mockResolvedValue({
      data: {
        items: [
          { id: 'r1', created_at: '2026-01-02T10:00:00Z', edit_reason: 'First edit' },
          { id: 'r2', created_at: '2026-03-04T10:00:00Z', edit_reason: 'Price correction' },
        ],
        total: 2,
      },
    });
    renderPage(deletable, '/?record=o1');
    const dialog = await screen.findByRole('dialog', { name: 'Order 1' });
    fireEvent.click(await within(dialog).findByRole('button', { name: /Revision history/ }));
    const reasons = await within(dialog).findAllByText(/^Reason: /);
    expect(reasons.map((node) => node.textContent)).toEqual([
      'Reason: Price correction',
      'Reason: First edit',
    ]);
    expect(erpRequest).toHaveBeenCalledWith(
      '/api/v1/entities/SalesOrder/o1/revisions',
      expect.anything(),
    );
  });
});
