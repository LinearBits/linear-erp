/**
 * @vitest-environment happy-dom
 */
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { FileTextIcon } from 'lucide-react';
import { Link, MemoryRouter, useNavigate } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineEntitySurface } from '@linearbits/sdk';
import {
  erpRequest,
  fetchEntitiesById,
  getEntity,
  getEntityLifecycle,
  listEntities,
  restoreEntity,
} from '@erp-platform/api/client';
import { resetAccountCloudStorageForTests } from '@/lib/persistence/accountCloudStorage';
import { resetAccountSessionForTests } from '@/lib/session/accountSession';
import { ErpApiError } from '@erp-platform/api/http';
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
  restoreEntity: vi.fn(async () => undefined),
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

describe('Entity table switches', () => {
  it.each(['/', '/?group=active'])('keeps each switch under its own header at %s', async (url) => {
    renderPage(
      defineEntitySurface({
        ...deletable,
        fields: [
          ...fields,
          { key: 'active', label: 'Active', type: 'boolean', column: true, editableIn: ['open'] },
          { key: 'code', label: 'Code', type: 'text', column: true },
          { key: 'status', label: 'Status', type: 'text', column: false },
          { key: 'enabled', label: 'Enabled', type: 'boolean', column: true },
        ],
        actions: [{ id: 'hold', label: 'Hold', run: vi.fn(), done: 'Held' }],
      }),
      url,
    );
    const row = (await screen.findByText('Order 1')).closest('tr')!;
    const table = row.closest('table')!;
    for (const label of ['Active', 'Enabled']) {
      const header = within(table).getByRole<HTMLTableCellElement>('columnheader', {
        name: `${label} Resize ${label.toLowerCase()} column`,
      });
      const cell = within(row)
        .getByRole('switch', { name: `Toggle ${label} for Order 1` })
        .closest('td')!;
      expect(header.classList.contains('erp-switch-column')).toBe(true);
      expect(cell.classList.contains('erp-switch-column')).toBe(true);
      expect(cell.cellIndex).toBe(header.cellIndex);
      expect(cell.querySelectorAll('button')).toHaveLength(1);
      expect(header.querySelector('[data-col-resize]')?.getAttribute('data-col-resize')).toBe(
        label.toLowerCase(),
      );
    }
    expect(within(table).getByRole('columnheader', { name: 'Actions' })).toBeTruthy();
    expect(listEntities).toHaveBeenCalledWith(
      'SalesOrder',
      expect.objectContaining({ fields: expect.arrayContaining(['updated_at', 'status']) }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Choose columns' }));
    expect(screen.getByTestId('column-menu').closest('.erp-scroll-fade')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Pin Enabled left' }));
    const pinned = within(table).getByRole<HTMLTableCellElement>('columnheader', {
      name: 'Enabled Resize enabled column',
    });
    expect(pinned.cellIndex).toBe(1);
    expect(pinned.classList.contains('erp-col-pinned')).toBe(true);
    expect(pinned.style.position).not.toBe('relative');
    expect(row.cells[1]?.querySelector('[role="switch"]')?.getAttribute('aria-label')).toBe(
      'Toggle Enabled for Order 1',
    );
  });
});

describe('EntityTablePage keys', () => {
  it('pages with comma and period within bounds and leaves search input alone', async () => {
    renderPage();
    await screen.findByText('Order 1');
    expect(press(',')).toBe(true);
    expect(press('.', screen.getByRole('searchbox'))).toBe(true);
    expect(press('.')).toBe(false);
    await screen.findByText('Order 26');
    expect(press('.')).toBe(true);
    expect(press(',')).toBe(false);
    await screen.findByText('Order 1');
  });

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
    fireEvent.click(screen.getByRole('button', { name: 'Row density: Compact' }));
    const compact = screen.getByRole<HTMLInputElement>('radio', { name: 'Compact' });
    const spacious = screen.getByRole<HTMLInputElement>('radio', { name: 'Spacious' });
    expect(compact.checked).toBe(true);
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
  it('cancels a pending search when resetting filters before the search commits', async () => {
    renderPage(boardSurface, '/?f.customer_id=c1');
    const reset = await screen.findByRole('button', { name: 'Reset filters' });
    const search = screen.getByRole<HTMLInputElement>('searchbox');
    fireEvent.change(search, { target: { value: 'pending' } });
    fireEvent.click(reset);
    expect(search.value).toBe('');
    await waitFor(() =>
      expect(listEntities).toHaveBeenLastCalledWith(
        'SalesOrder',
        expect.objectContaining({ filter: {}, q: '' }),
      ),
    );
  });

  it('copies a list link with the draft search and layout, without paging or create actions', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.spyOn(navigator.clipboard, 'writeText').mockImplementation(writeText);
    renderPage(
      readOnly,
      '/erp/sales/orders?view=cards&page=2&new=1&template=old&sort=-name&extra=skip',
    );
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: '  A & B  ' } });
    fireEvent.click(screen.getByRole('button', { name: 'Copy list link' }));
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith(
        new URL('/erp/sales/orders?q=A+%26+B&sort=-name&view=cards', window.location.href).href,
      ),
    );
  });

  it('sorts cards by an allowed field, restarts paging and restores the default order', async () => {
    renderPage(boardSurface, '/?view=cards&page=2');
    await screen.findByText('Order 26');
    fireEvent.click(screen.getByRole('button', { name: 'Sort records' }));
    expect(screen.queryByRole('button', { name: /Customer ·/ })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Name · Descending' }));
    await screen.findByText('Order 1');
    expect(listEntities).toHaveBeenLastCalledWith(
      'SalesOrder',
      expect.objectContaining({ page: 1, sort: '-name' }),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Sort records' }));
    fireEvent.click(screen.getByRole('button', { name: 'Default order' }));
    await waitFor(() =>
      expect(listEntities).toHaveBeenLastCalledWith(
        'SalesOrder',
        expect.objectContaining({ sort: undefined }),
      ),
    );
  });

  it('discards a pending search when applying a saved view with the same committed query', async () => {
    renderPage();
    await screen.findByText('Order 1');
    fireEvent.click(screen.getByTitle('Saved views'));
    fireEvent.change(screen.getByPlaceholderText('Name this view'), {
      target: { value: 'All orders' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save' }));
    const search = screen.getByRole<HTMLInputElement>('searchbox');
    fireEvent.change(search, { target: { value: 'pending' } });
    fireEvent.click(screen.getByTitle('Saved views'));
    fireEvent.click(screen.getByRole('button', { name: 'All orders' }));
    expect(search.value).toBe('');
  });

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

  it('opens a create link with its template already filled in, once', async () => {
    const presets = [{ id: 'walk-in', label: 'Walk-in', values: { name: 'Counter sale' } }];
    renderPage(
      defineEntitySurface({ ...deletable, allowCreate: true, presets }),
      '/?new=1&template=walk-in',
    );
    const dialog = await screen.findByRole('dialog', { name: 'New order' });
    await waitFor(() => expect(within(dialog).getByDisplayValue('Counter sale')).toBeTruthy());
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    fireEvent.click(await screen.findByRole('button', { name: /^Discard/ }));
    await waitFor(() => expect(screen.queryByRole('dialog', { name: 'New order' })).toBeNull());
    fireEvent.click(screen.getByRole('button', { name: 'New order' }));
    const again = await screen.findByRole('dialog', { name: 'New order' });
    expect(within(again).queryByDisplayValue('Counter sale')).toBeNull();
  });

  it('keeps search and creation visible when list tools are collapsed on a phone', async () => {
    const matchMedia = window.matchMedia.bind(window);
    const narrow = vi.spyOn(window, 'matchMedia').mockImplementation((query) => {
      const media = matchMedia(query);
      if (query === '(max-width: 639px)') Object.defineProperty(media, 'matches', { value: true });
      return media;
    });
    try {
      renderPage(defineEntitySurface({ ...boardSurface, allowCreate: true }));
      const toggle = await screen.findByRole('button', { name: 'List tools' });
      expect(toggle.getAttribute('aria-expanded')).toBe('false');
      expect(screen.getByRole('searchbox', { name: 'Search Orders' })).toBeTruthy();
      expect(screen.getByRole('button', { name: 'New order' })).toBeTruthy();
      expect(screen.queryByRole('button', { name: 'Table layout' })).toBeNull();
      fireEvent.click(toggle);
      expect(screen.getByRole('button', { name: 'Table layout' })).toBeTruthy();
      expect(screen.getByRole('button', { name: 'Copy list link' })).toBeTruthy();
      fireEvent.click(toggle);
      expect(screen.queryByRole('button', { name: 'Copy list link' })).toBeNull();
    } finally {
      narrow.mockRestore();
    }
  });

  it('puts New at the end of the filter row, once, with its shortcut and focus return', async () => {
    renderPage(defineEntitySurface({ ...boardSurface, allowCreate: true }));
    await screen.findByText('Order 1');
    const create = screen.getByRole('button', { name: 'New order' });
    const tools = create.parentElement!;
    expect(tools.contains(screen.getByRole('searchbox', { name: 'Search Orders' }))).toBe(true);
    expect(tools.contains(screen.getByRole('button', { name: /^Filter/ }))).toBe(true);
    expect(tools.lastElementChild).toBe(create);
    expect(create.closest('header')).toBeNull();

    create.focus();
    press('n');
    const dialog = await screen.findByRole('dialog', { name: 'New order' });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
    await waitFor(() => expect(document.activeElement).toBe(create));
  });

  it('shows no New button to someone who may not create', async () => {
    renderPage();
    await screen.findByText('Order 1');
    expect(screen.queryByRole('button', { name: 'New order' })).toBeNull();
  });

  describe('with nothing to list', () => {
    const nothing = () =>
      vi.mocked(listEntities).mockImplementation(async () => ({
        items: [],
        total: 0,
        page: 1,
        size: 25,
        hasMore: false,
      }));
    const stocked = vi.mocked(listEntities).getMockImplementation()!;
    afterEach(() => void vi.mocked(listEntities).mockImplementation(stocked));

    it('explains an unused list and offers the first record instead of an empty table', async () => {
      nothing();
      renderPage(defineEntitySurface({ ...deletable, allowCreate: true }));
      const heading = await screen.findByRole('heading', { name: 'Create your first order' });
      const card = heading.closest<HTMLElement>('[data-slot="empty-state-presentational"]')!;
      expect(within(card).getByText('Your orders show here once added.')).toBeTruthy();
      expect(screen.queryByRole('table')).toBeNull();
      // The page still has one New, and `n` still opens it.
      const create = screen.getByRole('button', { name: 'New order' });
      expect(card.contains(create)).toBe(true);
      press('n');
      await screen.findByRole('dialog', { name: 'New order' });
    });

    it('says every record is archived instead of offering a first one', async () => {
      vi.mocked(listEntities).mockImplementation(async (_entity, query = {}) => {
        const items = query.filter?.['include_archived'] ? ORDERS : [];
        return { items, total: items.length, page: 1, size: 25, hasMore: false };
      });
      renderPage(defineEntitySurface({ ...deletable, allowCreate: true }));
      await screen.findByText('All orders are archived');
      expect(screen.getByRole('columnheader', { name: /Name/ })).toBeTruthy();
      expect(screen.queryByRole('heading', { name: 'Create your first order' })).toBeNull();
      expect(screen.getByRole('button', { name: 'New order' })).toBeTruthy();
    });

    it('holds the empty state until it knows whether archived records exist', async () => {
      let answer: (total: number) => void = () => undefined;
      vi.mocked(listEntities).mockImplementation(async (_entity, query = {}) => {
        const total = query.filter?.['include_archived']
          ? await new Promise<number>((resolve) => {
              answer = resolve;
            })
          : 0;
        return { items: [], total, page: 1, size: 25, hasMore: false };
      });
      renderPage(defineEntitySurface({ ...deletable, allowCreate: true }));
      await waitFor(() =>
        expect(listEntities).toHaveBeenCalledWith(
          'SalesOrder',
          expect.objectContaining({ filter: { include_archived: true }, size: 1 }),
        ),
      );
      expect(screen.queryByRole('heading', { name: 'Create your first order' })).toBeNull();
      expect(screen.queryByText('No orders yet')).toBeNull();
      expect(screen.queryByText('All orders are archived')).toBeNull();
      answer(3);
      await screen.findByText('All orders are archived');
      expect(screen.queryByRole('heading', { name: 'Create your first order' })).toBeNull();
    });

    it('keeps the table header for a search without matches and clears it from there', async () => {
      nothing();
      renderPage(defineEntitySurface({ ...deletable, allowCreate: true }), '/?q=zebra');
      fireEvent.click(await screen.findByRole('button', { name: 'Clear search' }));
      expect(screen.getByRole('columnheader', { name: /Name/ })).toBeTruthy();
      await screen.findByRole('heading', { name: 'Create your first order' });
    });

    it('offers every record when only the open status is empty', async () => {
      vi.mocked(listEntities).mockImplementation(async (_entity, query = {}) => {
        const items = query.filter?.['status'] === 'closed' ? [] : ORDERS;
        return { items, total: items.length, page: 1, size: 25, hasMore: false };
      });
      renderPage(
        defineEntitySurface({ ...boardSurface, allowCreate: true, statusTabs: ['closed', 'open'] }),
      );
      const all = await screen.findByRole('button', { name: 'Show all orders' });
      expect(screen.getByRole('columnheader', { name: /Name/ })).toBeTruthy();
      expect(screen.queryByRole('heading', { name: 'Create your first order' })).toBeNull();
      fireEvent.click(all);
      expect(await screen.findByText('Order 1')).toBeTruthy();
    });
  });

  describe('with archived records', () => {
    const ARCHIVED = [
      { ...ORDERS[0]!, status: 'open', archived: true },
      { ...ORDERS[1]!, archived: true },
    ];
    const ACTIVE = { ...ORDERS[2]!, archived: false };
    const stocked = vi.mocked(listEntities).getMockImplementation()!;
    const policy = vi.mocked(getEntityLifecycle).getMockImplementation()!;
    afterEach(() => {
      vi.mocked(listEntities).mockImplementation(stocked);
      vi.mocked(getEntityLifecycle).mockImplementation(policy);
    });
    /** Lists `active` alone, and the archived orders with them when those are asked for. */
    const listing = (active: readonly (typeof ACTIVE)[] = []) => {
      vi.mocked(getEntityLifecycle).mockImplementation(async () => ({
        can_delete: false,
        archivable: true,
      }));
      vi.mocked(listEntities).mockImplementation(async (_entity, query = {}) => {
        const items = query.filter?.['include_archived'] ? [...ARCHIVED, ...active] : active;
        return { items, total: items.length, page: 1, size: 25, hasMore: false };
      });
    };
    const lastPage = () =>
      vi.mocked(listEntities).mock.calls.findLast(([, params]) => (params?.size ?? 0) > 1)?.[1];
    const archivable = defineEntitySurface({ ...deletable, allowCreate: true });

    it('shows them from the empty list, marked, and hides them again', async () => {
      listing();
      renderPage(archivable);
      fireEvent.click(await screen.findByRole('button', { name: 'Show archived' }));
      const table = (await screen.findByText('Order 1')).closest('table')!;
      expect(within(table).getAllByText('Archived')).toHaveLength(2);
      expect(lastPage()?.filter).toMatchObject({ include_archived: true });
      expect(lastPage()?.fields).toContain('archived');
      expect(screen.getByText('Archived orders are shown too')).toBeTruthy();
      expect(screen.getByRole('button', { name: 'Archived' }).getAttribute('aria-pressed')).toBe(
        'true',
      );
      expect(screen.queryByRole('heading', { name: 'Create your first order' })).toBeNull();

      fireEvent.click(screen.getByRole('button', { name: 'Hide archived orders' }));
      await screen.findByText('All orders are archived');
      expect(screen.queryByText('Archived orders are shown too')).toBeNull();
    });

    it('lists them beside the active ones from a link, and leaves on Reset', async () => {
      listing([ACTIVE]);
      renderPage(archivable, '/?archived=1');
      await screen.findByText('Order 3');
      expect(screen.getByText('Order 1')).toBeTruthy();
      expect(lastPage()?.filter).toMatchObject({ include_archived: true });

      fireEvent.click(screen.getByRole('button', { name: 'Archived' }));
      await waitFor(() => expect(screen.queryByText('Order 1')).toBeNull());
      expect(screen.getByText('Order 3')).toBeTruthy();
      expect(lastPage()?.filter).not.toHaveProperty('include_archived');
      expect(lastPage()?.fields).not.toContain('archived');
    });

    it('offers no way to them where records are never archived', async () => {
      renderPage(archivable, '/?archived=1');
      await screen.findByText('Order 1');
      await waitFor(() => expect(lastPage()?.filter).not.toHaveProperty('include_archived'));
      expect(screen.queryByText('Archived orders are shown too')).toBeNull();
    });

    it('restores one after asking, and offers an archived row nothing else', async () => {
      listing([ACTIVE]);
      renderPage(archivable, '/?archived=1');
      const archivedRow = (await screen.findByText('Order 1')).closest('tr')!;
      const activeRow = screen.getByText('Order 3').closest('tr')!;
      expect(within(activeRow).queryByRole('button', { name: 'Restore' })).toBeNull();
      expect(within(activeRow).getByRole('button', { name: 'Archive' })).toBeTruthy();
      expect(within(archivedRow).queryByRole('button', { name: 'Archive' })).toBeNull();

      fireEvent.click(within(archivedRow).getByRole('button', { name: 'Restore' }));
      const step = await screen.findByRole('dialog', { name: 'Restore: Order 1' });
      expect(
        within(step).getByText('Restore this order? It will show in active lists again.'),
      ).toBeTruthy();
      expect(restoreEntity).not.toHaveBeenCalled();
      vi.mocked(listEntities).mockClear();
      fireEvent.click(within(step).getByRole('button', { name: 'Restore' }));
      await waitFor(() => expect(restoreEntity).toHaveBeenCalledWith('SalesOrder', 'o1'));
      await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
      // The list and the count of archived records are read again.
      await waitFor(() => expect(listEntities).toHaveBeenCalled());
    });

    it('restores every ticked archived row at once', async () => {
      listing();
      renderPage(archivable, '/?archived=1');
      await screen.findByText('Order 1');
      for (const tick of ticks()) fireEvent.click(tick);
      fireEvent.click(within(bulkBar()!).getByRole('button', { name: 'Restore' }));
      fireEvent.click(
        within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Restore' }),
      );
      await waitFor(() => expect(restoreEntity).toHaveBeenCalledTimes(2));
    });

    it('says so on the board too, and shows them there', async () => {
      listing();
      renderPage(defineEntitySurface({ ...boardSurface, allowCreate: true }), '/?view=board');
      await screen.findByRole('heading', { name: 'All orders are archived' });
      expect(screen.queryByRole('heading', { name: 'Create your first order' })).toBeNull();
      fireEvent.click(screen.getByRole('button', { name: 'Show archived' }));
      const card = (await screen.findByRole('button', { name: 'Order 1' })).closest(
        'li, article, div',
      )!;
      expect(within(card.parentElement!).getAllByText('Archived').length).toBeGreaterThan(0);
    });
  });

  it('asks before a typed reason for a step is lost', async () => {
    renderPage(
      defineEntitySurface({
        ...deletable,
        actions: [
          {
            id: 'hold',
            label: 'Hold',
            run: vi.fn(),
            done: 'Held',
            reason: { label: 'Why', required: true },
          },
        ],
      }),
      '/?record=o1',
    );
    const detail = await screen.findByRole('dialog', { name: 'Order 1' });
    fireEvent.click(await within(detail).findByRole('button', { name: 'Hold' }));
    const step = await screen.findByRole('dialog', { name: 'Hold: Order 1' });
    fireEvent.change(within(step).getByRole('textbox'), { target: { value: 'Late' } });
    press('Escape', within(step).getByRole('textbox'));
    fireEvent.click(screen.getByRole('button', { name: 'Keep editing' }));
    expect(within(step).getByRole('textbox')).toHaveProperty('value', 'Late');
  });

  it('asks for the name before a person’s record is deleted, and a plain question for others', async () => {
    vi.mocked(erpRequest).mockResolvedValue({});
    const view = renderPage(
      defineEntitySurface({ ...deletable, entity: 'JobApplication', noun: 'Application' }),
      '/?record=o2',
    );
    fireEvent.click(await screen.findByRole('button', { name: 'Delete' }));
    const dialog = await screen.findByRole('alertdialog');
    const confirm = within(dialog).getByRole<HTMLButtonElement>('button', {
      name: 'Delete application',
    });
    expect(confirm.disabled).toBe(true);
    fireEvent.change(within(dialog).getByRole('textbox'), { target: { value: 'Order 2' } });
    expect(confirm.disabled).toBe(false);
    view.unmount();

    renderPage(deletable, '/?record=o2');
    fireEvent.click(await screen.findByRole('button', { name: 'Delete' }));
    const plain = await screen.findByRole('alertdialog');
    expect(within(plain).queryByRole('textbox')).toBeNull();
    expect(within(plain).getByRole('button', { name: 'Delete order' })).toBeTruthy();
  });

  it('says a linked record is gone, with a way back and nothing to retry', async () => {
    vi.mocked(getEntity).mockRejectedValueOnce(new ErpApiError('Not found', 404));
    renderPage(deletable, '/?record=o99');
    const dialog = await screen.findByRole('dialog', { name: 'Order' });
    expect(await within(dialog).findByText('This order was not found')).toBeTruthy();
    expect(within(dialog).queryByRole('button', { name: 'Try again' })).toBeNull();
    fireEvent.click(within(dialog).getByRole('button', { name: 'Back to orders' }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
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
