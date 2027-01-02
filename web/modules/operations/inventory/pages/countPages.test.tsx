// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ErpApiError } from '@erp-platform/api/http';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { SheetLineData } from '../lib/countSession';

type Entry = Record<string, unknown>;

const NOW = () => new Date().toISOString();
const PRODUCTS: Record<string, Record<string, unknown>> = {
  p1: { id: 'p1', name: 'Bolt', sku: 'B', barcode: '111' },
  p2: { id: 'p2', name: 'Nut', sku: 'N' },
  p3: { id: 'p3', name: 'Drill', sku: 'D' },
  p9: { id: 'p9', name: 'Washer', sku: 'W', barcode: '999' },
};

/** The server's side of one count sheet. */
const server = {
  status: 'in_progress',
  blind: false,
  lines: new Map<string, SheetLineData>(),
  people: { u1: 'Me', u2: 'Sam' } as Record<string, string>,
  down: false,
  approvalNote: '',
  approvesItself: false,
  calls: [] as { readonly name: string; readonly body: Entry }[],
};

const page = (lines: readonly SheetLineData[]) => ({
  stock_count_id: 'c1',
  count_number: 'SC-7',
  warehouse_id: 'w1',
  count_type: 'full_count',
  status: server.status,
  part: { bin_prefix: 'A-' },
  started_at: '2026-12-22T08:00:00Z',
  as_of: NOW(),
  ...(server.blind ? { blind: true } : {}),
  lines: server.blind ? lines.map(({ expected: _books, ...line }) => line) : lines,
  total: server.lines.size,
  people: server.people,
});

function save(entry: Entry) {
  const id = String(entry['product_id']);
  const stored = server.lines.get(id);
  const answer = { product_id: id };
  if ((stored?.counted_at ?? '') !== entry['seen_counted_at']) {
    return { ...answer, status: 'changed', line: stored };
  }
  if (entry['counted_quantity'] === undefined) {
    if (stored?.added) {
      server.lines.delete(id);
      return { ...answer, status: 'saved' };
    }
    server.lines.set(id, { product_id: id, expected: stored?.expected ?? 0 });
    return { ...answer, status: 'saved', line: server.lines.get(id) };
  }
  const line = {
    expected: 0,
    ...stored,
    ...(stored ? {} : { added: true }),
    product_id: id,
    counted_quantity: Number(entry['counted_quantity']),
    counted_at: String(entry['counted_at']),
    counted_by: 'u1',
    serial_numbers: (entry['serial_numbers'] as string[] | undefined) ?? [],
  };
  server.lines.set(id, line);
  return { ...answer, status: 'saved', line };
}

const callErpFunction = vi.fn(async (name: string, body: Entry): Promise<unknown> => {
  server.calls.push({ name, body });
  if (server.down) throw new TypeError('Failed to fetch');
  switch (name) {
    case 'getStockCountSheet':
      return page([...server.lines.values()]);
    case 'saveStockCountLines':
      if (server.status !== 'in_progress') {
        throw new ErpApiError('This count is finished.', 409);
      }
      return { lines: (body['lines'] as Entry[]).map(save), people: server.people };
    case 'getStockCountUnits':
      return {
        tracks_serials: body['product_id'] === 'p3',
        tracks_batches: false,
        serial_numbers: ['S1', 'S2'],
        batches: [],
      };
    case 'lookupBarcode':
      return body['barcode'] === '999'
        ? { matches: [{ entityType: 'product', entityId: 'p9' }] }
        : { matches: [] };
    case 'completeStockCount':
      server.status = 'completed';
      return {
        status: server.approvesItself ? 'approved' : 'completed',
        ...(server.approvalNote ? { approval_note: server.approvalNote } : {}),
      };
    case 'startStockCount':
      return { stock_count_id: 'c1', status: 'in_progress' };
    default:
      return {};
  }
});
const sent = (name: string) => server.calls.filter((c) => c.name === name).map((c) => c.body);

const listEntities = vi.fn(async (entity: string, options: { filter?: Entry }) => {
  const ids = ((options.filter?.['id'] as { $in?: string[] } | undefined)?.$in ?? []).map(String);
  const items =
    entity === 'Product'
      ? ids.map((id) => PRODUCTS[id]).filter(Boolean)
      : entity === 'Warehouse'
        ? ids.map((id) => ({ id, name: 'Main store' }))
        : entity === 'StockCount' && options.filter?.['status'] === 'in_progress'
          ? [
              {
                id: 'c1',
                count_number: 'SC-7',
                warehouse_id: 'w1',
                count_type: 'full_count',
                part: { bin_prefix: 'A-' },
              },
            ]
          : entity === 'StockCount' && options.filter?.['id'] === 'review'
            ? [{ id: 'review', status: server.status, count_number: 'SC-Review' }]
            : entity === 'StockCountItem'
              ? [
                  {
                    id: 'r1',
                    product_id: 'p1',
                    counted_quantity: 3,
                    expected_quantity: 5,
                    variance: -2,
                  },
                  {
                    id: 'r2',
                    product_id: 'p2',
                    counted_quantity: 2,
                    expected_quantity: 2,
                    variance: 0,
                    differences: { serials_found: ['S-1'] },
                  },
                ]
              : [];
  return { items, total: items.length, page: 1, size: 100, hasMore: false };
});

vi.mock('@erp-platform/api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp-platform/api/client')>()),
  callErpFunction: (name: string, body: Entry) => callErpFunction(name, body),
  listEntities: (entity: string, options: { filter?: Entry }) => listEntities(entity, options),
  fetchEntitiesById: async (_entity: string, ids: readonly string[]) =>
    ids.map((id) => ({ id, name: 'Main store' })),
}));
vi.mock('@erp/hooks/useErpActionContext', () => ({ useErpViewer: () => ({ userId: 'u1' }) }));
vi.mock('@erp/hooks/useErpSession', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@erp/hooks/useErpSession')>()),
  useErpCan: () => () => true,
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    description,
    actions,
    children,
  }: {
    readonly title: string;
    readonly description?: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <h1>{title}</h1>
      <p>{description}</p>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));
vi.mock('@erp/components/RefPicker', () => ({
  RefPicker: (props: {
    readonly label: string;
    readonly value: string;
    readonly onChange: (id: string) => void;
  }) => (
    <input
      aria-label={props.label}
      value={props.value}
      onChange={(e) => props.onChange(e.target.value)}
    />
  ),
}));
const toast = vi.hoisted(() => vi.fn());
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: toast }),
}));

import CountSheetPage from './CountSheetPage';
import CountReviewPage from './CountReviewPage';
import CountStartPage from './CountStartPage';

beforeEach(() => {
  server.status = 'in_progress';
  server.blind = false;
  server.down = false;
  server.approvalNote = '';
  server.approvesItself = false;
  server.calls = [];
  toast.mockClear();
  server.lines = new Map([
    ['p1', { product_id: 'p1', expected: 5 }],
    ['p2', { product_id: 'p2', expected: 2 }],
  ]);
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Where() {
  return <output data-testid="where">{useLocation().pathname}</output>;
}
const where = () => screen.getByTestId('where').textContent;

const show = (url: string) =>
  render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route path="/erp/inventory/count" element={<CountStartPage />} />
        <Route path="/erp/inventory/count/:id" element={<CountSheetPage />} />
        <Route path="/erp/inventory/counts/:id" element={<CountReviewPage />} />
        <Route path="*" element={<span />} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );

async function openSheet() {
  show('/erp/inventory/count/c1');
  await screen.findByRole('textbox', { name: 'Counted Bolt' });
}
const box = (name: string) => screen.getByRole<HTMLInputElement>('textbox', { name });
const count = (name: string, value: string) =>
  fireEvent.change(box(`Counted ${name}`), { target: { value } });
const saved = () => screen.findByText(/Everything you counted is saved/, {}, { timeout: 3000 });
const scan = (code: string) => {
  const input = screen.getByLabelText<HTMLInputElement>(/scan/i, { selector: 'input' });
  fireEvent.change(input, { target: { value: code } });
  fireEvent.submit(input.closest('form') ?? input);
};

describe('CountStartPage', () => {
  it('starts a count of part of a warehouse and opens its sheet', async () => {
    show('/erp/inventory/count');
    fireEvent.change(screen.getByLabelText('Warehouse'), { target: { value: 'w1' } });
    fireEvent.change(screen.getByRole('textbox', { name: /Only bins that start with/ }), {
      target: { value: 'A-' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Start counting' }));
    await waitFor(() => expect(where()).toBe('/erp/inventory/count/c1'));
    expect(sent('startStockCount')[0]).toMatchObject({
      warehouse_id: 'w1',
      count_type: 'full_count',
      bin_prefix: 'A-',
      id: expect.any(String),
    });
  });

  it('sends the same id when a start is tried again', async () => {
    show('/erp/inventory/count');
    fireEvent.change(screen.getByLabelText('Warehouse'), { target: { value: 'w1' } });
    server.down = true;
    fireEvent.click(screen.getByRole('button', { name: 'Start counting' }));
    await waitFor(() => expect(sent('startStockCount')).toHaveLength(1));
    server.down = false;
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'Start counting' })).toHaveProperty(
        'disabled',
        false,
      ),
    );
    fireEvent.click(screen.getByRole('button', { name: 'Start counting' }));
    await waitFor(() => expect(where()).toBe('/erp/inventory/count/c1'));
    const [first, second] = sent('startStockCount');
    expect(second?.['id']).toBe(first?.['id']);
  });

  it('lists the counts people are working on', async () => {
    show('/erp/inventory/count');
    fireEvent.click(screen.getByRole('tab', { name: /Being counted/i }));
    const link = await screen.findByRole('link', { name: 'Continue counting SC-7' });
    expect(link.getAttribute('href')).toBe('/erp/inventory/count/c1');
    expect(screen.getByText('SC-7 · Main store')).toBeTruthy();
  });

  it('finds an existing count by bin and narrows it to the selected warehouse', async () => {
    show('/erp/inventory/count?warehouse=w2');
    fireEvent.click(screen.getByRole('tab', { name: /Being counted/i }));
    const search = await screen.findByRole('searchbox', { name: 'Search open counts' });
    fireEvent.change(search, { target: { value: 'bin A-' } });
    expect(screen.getByRole('link', { name: 'Continue counting SC-7' })).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Selected warehouse only' }));
    expect(screen.getByText('No matching counts')).toBeTruthy();
    fireEvent.click(screen.getByRole('tab', { name: /New count/i }));
    fireEvent.change(screen.getByLabelText('Warehouse'), { target: { value: 'w1' } });
    expect(screen.getByText('A count is already underway in this warehouse.')).toBeTruthy();
    fireEvent.click(screen.getByRole('tab', { name: /Being counted/i }));
    expect(screen.getByRole('link', { name: 'Continue counting SC-7' })).toBeTruthy();
  });

  it('asks before leaving a typed count scope to resume an existing count', async () => {
    show('/erp/inventory/count');
    fireEvent.change(screen.getByRole('textbox', { name: /Only bins that start with/ }), {
      target: { value: 'B-' },
    });
    fireEvent.click(screen.getByRole('tab', { name: /Being counted/i }));
    fireEvent.click(await screen.findByRole('link', { name: 'Continue counting SC-7' }));
    expect(screen.getByRole('alertdialog')).toBeTruthy();
    expect(where()).toBe('/erp/inventory/count');
  });

  it('switches back to New count and shows the error when starting without a warehouse from Being counted', async () => {
    show('/erp/inventory/count');
    fireEvent.click(screen.getByRole('tab', { name: /Being counted/i }));
    expect(screen.getByRole('tab', { name: /Being counted/i }).getAttribute('aria-selected')).toBe(
      'true',
    );
    fireEvent.click(screen.getByRole('button', { name: 'Start counting' }));
    expect(await screen.findByText('Choose the warehouse you are counting.')).toBeTruthy();
    expect(screen.getByRole('tab', { name: /New count/i }).getAttribute('aria-selected')).toBe(
      'true',
    );
    expect(sent('startStockCount')).toEqual([]);
  });
});

describe('CountReviewPage', () => {
  it('filters review rows without changing the approval count', async () => {
    server.status = 'completed';
    show('/erp/inventory/counts/review');
    fireEvent.click(await screen.findByRole('button', { name: 'Serials or batches' }));
    expect(screen.getByText('Found: S-1')).toBeTruthy();
    expect(screen.queryByText('Bolt')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Approve and post' }));
    expect(screen.getByRole('alertdialog').textContent).toContain('2 lines change');
  });

  it('guards repeated approval clicks and keeps confirm dialog locked while busy', async () => {
    server.status = 'completed';
    let resolveCancel!: (v: unknown) => void;
    callErpFunction.mockImplementationOnce(
      () =>
        new Promise((r) => {
          resolveCancel = r;
        }),
    );
    show('/erp/inventory/counts/review');
    fireEvent.click(await screen.findByRole('button', { name: 'Cancel count' }));
    const dialog = screen.getByRole('alertdialog');
    const confirmBtn = within(dialog).getByRole('button', { name: 'Cancel count' });
    fireEvent.click(confirmBtn);
    fireEvent.click(confirmBtn);
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(callErpFunction).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('alertdialog')).toBeTruthy();
    await act(async () => {
      resolveCancel({ status: 'cancelled' });
    });
  });
});

describe('CountSheetPage', () => {
  it('locates a barcode without adding units or looking up off-sheet products', async () => {
    await openSheet();
    fireEvent.click(screen.getByRole('switch', { name: 'Locate only' }));
    scan('111');
    expect(screen.getByText('Located Bolt. Count unchanged.')).toBeTruthy();
    expect(box('Counted Bolt').value).toBe('');
    scan('999');
    expect(screen.getByText('No line on this sheet has that code.')).toBeTruthy();
    expect(sent('lookupBarcode')).toHaveLength(0);
    expect(sent('saveStockCountLines')).toHaveLength(0);
  });

  it('jumps to an uncounted line beyond the render limit and returns to earlier lines', async () => {
    server.lines.set('p1', {
      product_id: 'p1',
      expected: 5,
      counted_quantity: 5,
      counted_at: NOW(),
    });
    server.lines.set('p2', {
      product_id: 'p2',
      expected: 2,
      counted_quantity: 2,
      counted_at: NOW(),
    });
    for (let i = 0; i < 150; i++) {
      const id = `p${i + 10}`;
      server.lines.set(id, { product_id: id, expected: 1, counted_quantity: 1, counted_at: NOW() });
    }
    server.lines.set('p9', { product_id: 'p9', expected: 1 });
    await openSheet();
    expect(screen.queryByRole('textbox', { name: 'Counted Washer' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Next blank' }));
    const target = await screen.findByRole('textbox', { name: 'Counted Washer' });
    await waitFor(() => expect(document.activeElement).toBe(target));
    fireEvent.click(screen.getByRole('button', { name: 'Show earlier lines' }));
    expect(box('Counted Bolt').value).toBe('5');
  });

  it('keeps an invalid draft on scan and isolates the affected line without exposing blind counts', async () => {
    server.blind = true;
    await openSheet();
    count('Bolt', '-1');
    scan('111');
    expect(box('Counted Bolt').value).toBe('-1');
    expect(screen.getByText(/Resolve the issue on Bolt/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /Issues/ }));
    expect(screen.queryByRole('textbox', { name: 'Counted Nut' })).toBeNull();
    expect(screen.queryByRole('columnheader', { name: 'Books' })).toBeNull();
    count('Bolt', '2');
    expect(screen.getByText('No issues to resolve')).toBeTruthy();
  });

  it('finds barcode text and jumps to tracked items using the next blank action', async () => {
    server.lines.set('p3', { product_id: 'p3', expected: 2, tracks_serials: true });
    await openSheet();
    const search = screen.getByRole('searchbox', { name: 'Find a line' });
    fireEvent.change(search, { target: { value: '111' } });
    expect(screen.queryByRole('textbox', { name: 'Counted Nut' })).toBeNull();
    count('Bolt', '1');
    fireEvent.click(screen.getByRole('button', { name: 'Next blank' }));
    const tracked = await screen.findByRole('button', { name: 'Serial numbers of Drill' });
    await waitFor(() => expect(document.activeElement).toBe(tracked));
  });

  it('saves each count as it is made, with the time the shelf was counted', async () => {
    await openSheet();
    count('Bolt', '3');
    await saved();
    const [body] = sent('saveStockCountLines');
    expect(body).toMatchObject({
      stock_count_id: 'c1',
      lines: [{ product_id: 'p1', counted_quantity: 3, seen_counted_at: '' }],
    });
    expect(Date.parse(String((body?.['lines'] as Entry[])[0]?.['counted_at']))).not.toBeNaN();
    expect(server.lines.get('p1')?.counted_quantity).toBe(3);
  });

  it('goes on where another device stopped, and says who counted', async () => {
    server.lines.set('p1', {
      product_id: 'p1',
      expected: 5,
      counted_quantity: 4,
      counted_at: '2026-12-22T09:00:00Z',
      counted_by: 'u2',
    });
    await openSheet();
    expect(box('Counted Bolt').value).toBe('4');
    expect(screen.getByText('Sam')).toBeTruthy();
    expect(box('Counted Nut').value).toBe('');
  });

  it('does not overwrite what somebody else counted meanwhile', async () => {
    await openSheet();
    server.lines.set('p1', {
      product_id: 'p1',
      expected: 5,
      counted_quantity: 4,
      counted_at: '2026-12-22T09:00:00Z',
      counted_by: 'u2',
    });
    count('Bolt', '1');
    const both = await screen.findByRole(
      'button',
      { name: 'Two shelves: 5 together' },
      { timeout: 3000 },
    );
    expect(screen.getByText(/Sam counted 4 here meanwhile. Your 1 is not saved./)).toBeTruthy();
    expect(server.lines.get('p1')?.counted_quantity).toBe(4);
    fireEvent.click(both);
    await saved();
    expect(server.lines.get('p1')?.counted_quantity).toBe(5);
  });

  it('keeps what is counted without a connection and sends it when there is one', async () => {
    await openSheet();
    server.down = true;
    count('Bolt', '3');
    await screen.findByText(/1 count not saved yet/, {}, { timeout: 3000 });
    expect(box('Counted Bolt').value).toBe('3');
    const leaving = new Event('beforeunload', { cancelable: true });
    window.dispatchEvent(leaving);
    expect(leaving.defaultPrevented).toBe(true);
    server.down = false;
    act(() => void window.dispatchEvent(new Event('online')));
    await saved();
    expect(server.lines.get('p1')?.counted_quantity).toBe(3);
  });

  it('focuses the quantity when an item is added manually', async () => {
    await openSheet();
    fireEvent.click(screen.getByRole('button', { name: 'Add a found item' }));
    const dialog = within(await screen.findByRole('dialog', { name: 'Add a found item' }));
    fireEvent.change(dialog.getByRole('textbox', { name: 'Item' }), { target: { value: 'p9' } });
    const add = dialog.getByRole('button', { name: 'Add to the sheet' });
    await waitFor(() => expect(add).toHaveProperty('disabled', false));
    fireEvent.click(add);
    const quantity = await screen.findByRole('textbox', { name: 'Counted Washer' });
    await waitFor(() => expect(document.activeElement).toBe(quantity));
    expect(sent('saveStockCountLines')).toHaveLength(0);
  });

  it('puts a scanned item the books do not expect on the sheet', async () => {
    await openSheet();
    scan('999');
    expect(await screen.findByRole('textbox', { name: 'Counted Washer' })).toHaveProperty(
      'value',
      '1',
    );
    expect(screen.getByText('Found, not expected here')).toBeTruthy();
    await saved();
    expect(server.lines.get('p9')).toMatchObject({ added: true, counted_quantity: 1 });
    fireEvent.click(screen.getByRole('button', { name: 'Take Washer off the count' }));
    await waitFor(() => expect(server.lines.has('p9')).toBe(false), { timeout: 3000 });
    await waitFor(() =>
      expect(screen.queryByRole('textbox', { name: 'Counted Washer' })).toBeNull(),
    );
  });

  it.each(['S8', 'S2, S8, S8'])(
    'counts a tracked item by its serial numbers with %s',
    async (input) => {
      server.lines.set('p3', { product_id: 'p3', expected: 2, tracks_serials: true });
      await openSheet();
      fireEvent.click(await screen.findByRole('button', { name: 'Serial numbers of Drill' }));
      const sheet = await screen.findByRole('dialog', { name: 'Drill' });
      fireEvent.click(await within(sheet).findByRole('checkbox', { name: 'S2' }));
      const typed = within(sheet).getByRole('textbox', { name: /Serial number/ });
      fireEvent.change(typed, { target: { value: input } });
      fireEvent.submit(typed.closest('form')!);
      expect(within(sheet).getByText('S8')).toBeTruthy();
      fireEvent.submit(typed.closest('form')!);
      await saved();
      expect(server.lines.get('p3')).toMatchObject({
        counted_quantity: 2,
        serial_numbers: ['S2', 'S8'],
      });
    },
  );

  it('hides the books from a counter when the company counts blind', async () => {
    server.blind = true;
    await openSheet();
    expect(screen.queryByRole('columnheader', { name: 'Books' })).toBeNull();
    expect(screen.queryByRole('button', { name: /same as the books/ })).toBeNull();
    expect(screen.queryByRole('button', { name: /Differences/ })).toBeNull();
  });

  it('asks what happens to lines nobody counted before a full count is finished', async () => {
    await openSheet();
    count('Bolt', '3');
    await saved();
    fireEvent.click(screen.getByRole('button', { name: 'Finish the count' }));
    const ask = await screen.findByRole('dialog', { name: '1 line is not counted' });
    fireEvent.click(within(ask).getByRole('radio', { name: /Count them as 0/ }));
    fireEvent.click(within(ask).getByRole('button', { name: 'Finish the count' }));
    await waitFor(() => expect(where()).toBe('/erp/inventory/counts/c1'));
    expect(sent('completeStockCount')).toEqual([{ stock_count_id: 'c1', blank_lines: 'zero' }]);
  });

  it('sends the last count before it finishes', async () => {
    await openSheet();
    count('Bolt', '3');
    count('Nut', '2');
    fireEvent.click(screen.getByRole('button', { name: 'Finish the count' }));
    await waitFor(() => expect(where()).toBe('/erp/inventory/counts/c1'));
    const order = server.calls.map((c) => c.name);
    expect(order.indexOf('saveStockCountLines')).toBeLessThan(order.indexOf('completeStockCount'));
    expect(server.lines.get('p2')?.counted_quantity).toBe(2);
  });

  it('says why a finished count waits for approval', async () => {
    server.approvalNote = 'Losses over 100 need the manager.';
    await openSheet();
    count('Bolt', '3');
    count('Nut', '2');
    fireEvent.click(screen.getByRole('button', { name: 'Finish the count' }));
    await waitFor(() =>
      expect(toast).toHaveBeenCalledWith(
        'Count finished and sent for approval. Losses over 100 need the manager.',
        'info',
      ),
    );
  });

  it('does not ask for the approval of a count the rules approved', async () => {
    server.approvesItself = true;
    await openSheet();
    count('Bolt', '3');
    count('Nut', '2');
    fireEvent.click(screen.getByRole('button', { name: 'Finish the count' }));
    await waitFor(() =>
      expect(toast).toHaveBeenCalledWith('Count finished. The differences are posted.', 'success'),
    );
  });

  it('says that the count was finished while this person counted', async () => {
    await openSheet();
    server.status = 'completed';
    count('Bolt', '3');
    expect(
      await screen.findByText(/This count was finished/, { selector: 'p' }, { timeout: 3000 }),
    ).toBeTruthy();
    expect(box('Counted Bolt').disabled).toBe(true);
  });

  it('opens the review of a count that is no longer counted', async () => {
    server.status = 'approved';
    show('/erp/inventory/count/c1');
    await waitFor(() => expect(where()).toBe('/erp/inventory/counts/c1'));
  });

  it('lists the lines and gets them back after a search finds none', async () => {
    await openSheet();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a line' }), {
      target: { value: 'zzz' },
    });
    expect(screen.getByText('No line matches “zzz”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show every line' }));
    expect(box('Counted Nut')).toBeTruthy();
  });

  it('asks before leaving notes that were not saved', async () => {
    await openSheet();
    fireEvent.change(box('Notes'), { target: { value: 'Top shelf damp' } });
    fireEvent.click(screen.getByRole('link', { name: 'Stock counts' }));
    const ask = screen.getByRole('alertdialog', { name: 'Leave the count?' });
    expect(
      within(ask).getByText('The notes you wrote are saved when the count is finished.'),
    ).toBeTruthy();
    expect(where()).toBe('/erp/inventory/count/c1');
  });
});
