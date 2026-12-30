/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { Link, MemoryRouter, useLocation } from 'react-router-dom';
import { usePageShortcuts } from '@erp/components/pageKeys';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { LabelItem } from '../lib/labels';

const mocks = vi.hoisted(() => ({ loadLabelItems: vi.fn() }));

const item = (id: string, name: string, barcode: string): LabelItem => ({
  key: `product:${id}`,
  productId: id,
  name,
  variantName: '',
  sku: '',
  barcode,
  price: 10,
  copies: 1,
});

const PICKED = [item('p1', 'Linen shirt', '88001001'), item('p2', 'Wool scarf', '88001002')];

const answers: Record<string, (key: string) => unknown> = {
  'entity:Product:catalog-labels:preload:': () => PICKED,
  'entity:Product:catalog-labels:search:': (key) =>
    key.endsWith(':zzz')
      ? { items: [], total: 0 }
      : key.endsWith(':multi')
        ? {
            items: [
              { id: 'p1', name: 'Linen shirt' },
              { id: 'p2', name: 'Wool scarf' },
            ],
            total: 30,
          }
        : { items: [{ id: 'p3', name: 'Cotton cap', sku: 'CC-3' }], total: 30 },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const name = Object.keys(answers).find((prefix) => key?.startsWith(prefix));
    return {
      data: name && key ? answers[name]?.(key) : undefined,
      error: null,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: name ? Date.now() : null,
    };
  },
}));
vi.mock('../lib/labelReads', () => ({
  LABEL_PRODUCT_FIELDS: ['id'],
  loadLabelItems: mocks.loadLabelItems,
}));
vi.mock('@erp-platform/api/client', () => ({ listEntities: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCurrency: () => 'USD' }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({
    title,
    actions,
    children,
  }: {
    readonly title: string;
    readonly actions?: ReactNode;
    readonly children: ReactNode;
  }) => (
    <section aria-label={title}>
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import LabelsPage from './LabelsPage';

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function Shortcuts() {
  const keys = usePageShortcuts();
  return (
    <output aria-label="Page shortcuts">
      {keys.map(({ key, label }) => `${key}: ${label}`).join('; ')}
    </output>
  );
}

function renderLabels(entry: string) {
  render(
    <MemoryRouter initialEntries={[entry]}>
      <LabelsPage />
      <Where />
      <Shortcuts />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  mocks.loadLabelItems.mockReset();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('LabelsPage', () => {
  it('adds only the visible results and blocks printing until the complete queue loads', async () => {
    let resolve: (items: LabelItem[]) => void = () => {};
    mocks.loadLabelItems.mockReturnValue(
      new Promise<LabelItem[]>((done) => {
        resolve = done;
      }),
    );
    renderLabels('/erp/catalog/labels?ids=p1&q=multi');
    fireEvent.click(screen.getByRole('button', { name: 'Add all 2 shown' }));
    expect(mocks.loadLabelItems).toHaveBeenCalledWith(['p1', 'p2'], []);
    expect(screen.getByRole('button', { name: 'Print 2 labels' })).toHaveProperty('disabled', true);
    expect(document.querySelector('.erp-label-print')).toBeNull();
    await act(async () => resolve(PICKED));
    expect(screen.getByRole('button', { name: 'Print 4 labels' })).toHaveProperty(
      'disabled',
      false,
    );
  });

  it('sorts the print queue and restores a removed row with its copies', async () => {
    mocks.loadLabelItems.mockResolvedValue([item('p3', 'Cotton cap', '88001003')]);
    renderLabels('/erp/catalog/labels?ids=p1,p2');
    fireEvent.click(screen.getByRole('button', { name: 'Add Cotton cap' }));
    const list = screen.getByRole('list', { name: 'Labels to print' });
    const copies = await within(list).findByRole('spinbutton', { name: 'Copies of Cotton cap' });
    fireEvent.change(copies, { target: { value: '3' } });
    fireEvent.click(screen.getByRole('button', { name: 'Sort by name' }));
    expect(list.firstElementChild?.textContent).toContain('Cotton cap');
    fireEvent.click(screen.getByRole('button', { name: 'Remove Cotton cap' }));
    fireEvent.click(screen.getByRole('button', { name: 'Undo removal' }));
    expect(list.firstElementChild?.textContent).toContain('Cotton cap');
    expect(screen.getByRole('button', { name: 'Print 5 labels' })).toBeTruthy();
  });

  it('lists the products picked by link and prints them with the p key', () => {
    const print = vi.fn();
    Object.defineProperty(window, 'print', { value: print, configurable: true });
    renderLabels('/erp/catalog/labels?ids=p1,p2');
    const labels = screen.getByRole('list', { name: 'Labels to print' });
    expect(labels.querySelectorAll('li')).toHaveLength(2);
    const button = screen.getByRole('button', { name: 'Print 2 labels' });
    expect(button.getAttribute('aria-keyshortcuts')).toBe('p');
    fireEvent.keyDown(document.body, { key: 'p' });
    expect(print).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('status', { name: 'Page shortcuts' }).textContent).toBe(
      'p: Print labels',
    );
  });

  it('hands focus to the emptied list after every label is cleared', async () => {
    renderLabels('/erp/catalog/labels?ids=p1,p2');
    const clear = screen.getByRole('button', { name: 'Clear' });
    clear.focus();
    fireEvent.click(clear);
    fireEvent.click(screen.getByRole('button', { name: 'Clear labels' }));
    expect(screen.getByText('No labels yet')).toBeTruthy();
    const list = screen.getByText('No labels yet').closest('[tabindex="-1"]');
    expect(list).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(list));
  });

  it('moves focus to the next label after one is removed', async () => {
    renderLabels('/erp/catalog/labels?ids=p1,p2');
    const remove = screen.getByRole('button', { name: 'Remove Linen shirt' });
    remove.focus();
    fireEvent.click(remove);
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole('button', { name: 'Remove Wool scarf' }),
      ),
    );
  });

  it('says how many products the search shows of all it found', () => {
    renderLabels('/erp/catalog/labels');
    expect(screen.getByText('Showing 1 of 30 products. Search to narrow them down.')).toBeTruthy();
  });

  it('keeps the search in the URL and clears a search that found nothing', () => {
    renderLabels('/erp/catalog/labels?q=zzz&preset=a4-24');
    expect(screen.getByText('No matches for “zzz”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
      '/erp/catalog/labels?preset=a4-24',
    );
    expect((screen.getByRole('searchbox') as HTMLInputElement).value).toBe('');
  });

  it('follows a link that drops the search instead of writing it back', async () => {
    render(
      <MemoryRouter initialEntries={['/erp/catalog/labels?q=zzz']}>
        <LabelsPage />
        <Link to="/erp/catalog/labels">All labels</Link>
        <Where />
      </MemoryRouter>,
    );
    const search = screen.getByRole('searchbox') as HTMLInputElement;
    expect(search.value).toBe('zzz');
    fireEvent.click(screen.getByRole('link', { name: 'All labels' }));
    expect(search.value).toBe('');
    await act(() => new Promise((resolve) => window.setTimeout(resolve, 250)));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
      '/erp/catalog/labels',
    );
    expect(search.value).toBe('');
  });

  it('writes typed search text to the URL once typing pauses', async () => {
    renderLabels('/erp/catalog/labels?preset=a4-24');
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: ' cap ' } });
    await waitFor(() =>
      expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
        '/erp/catalog/labels?preset=a4-24&q=cap',
      ),
    );
    expect((screen.getByRole('searchbox') as HTMLInputElement).value).toBe(' cap ');
  });
});
