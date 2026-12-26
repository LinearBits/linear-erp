// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import {
  invalidateErpResources,
  resetErpResourcesForTests,
} from '@erp-platform/api/useErpResource';
import KnowledgeBasePage from './KnowledgeBasePage';

const listEntities = vi.fn();
const getEntity = vi.fn();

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
      {actions}
      {children}
    </section>
  ),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: (...args: unknown[]) => listEntities(...args) as Promise<unknown>,
  getEntity: (...args: unknown[]) => getEntity(...args) as Promise<unknown>,
  fetchEntitiesById: () => Promise.resolve([]),
}));
vi.mock('../hooks/useBookmarks', () => ({ useBookmarks: () => [[], vi.fn()] }));

const ARTICLES = [
  {
    id: 'a1',
    title: 'Closing the till',
    category: 'Store operations',
    updated_at: '2026-11-18T10:00:00Z',
  },
  { id: 'a2', title: 'Opening the store', category: 'Store operations', updated_at: '' },
];

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderAt(search = '') {
  return render(
    <MemoryRouter initialEntries={[`/erp/knowledge${search}`]}>
      <KnowledgeBasePage />
      <Where />
    </MemoryRouter>,
  );
}

const where = () => screen.getByRole('status', { name: 'Location' }).textContent;

beforeEach(() => {
  resetErpResourcesForTests();
  listEntities.mockReset();
  getEntity.mockReset();
  listEntities.mockImplementation((_entity: string, opts: { q?: string }) =>
    Promise.resolve(opts.q ? { items: [], total: 0 } : { items: ARTICLES, total: ARTICLES.length }),
  );
  getEntity.mockImplementation((_entity: string, id: string) =>
    Promise.resolve({
      ...ARTICLES.find((a) => a.id === id),
      content: `# ${id === 'a1' ? 'Count the cash' : 'Unlock the door'}`,
    }),
  );
});
afterEach(cleanup);

describe('KnowledgeBasePage', () => {
  it('lists the published articles and reads the first one', async () => {
    renderAt();
    const list = await screen.findByRole('list', { name: 'Published articles' });
    expect(within(list).getByRole('button', { name: /Closing the till/ })).toBeTruthy();
    expect(within(list).getByText('Nov 18, 2026')).toBeTruthy();
    expect(await screen.findByRole('heading', { name: 'Closing the till' })).toBeTruthy();
    expect(await screen.findByText('Count the cash')).toBeTruthy();
  });

  it('tells a search with no results apart from an empty knowledge base', async () => {
    renderAt('?q=refunds');
    expect(await screen.findByText('No articles match “refunds”')).toBeTruthy();
    expect(screen.getByText('The search looks at article titles and categories.')).toBeTruthy();
    expect(screen.queryByText('No published articles yet')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Clear the search' }));
    expect(await screen.findByRole('list', { name: 'Published articles' })).toBeTruthy();
    expect(where()).toBe('/erp/knowledge');
  });

  it('keeps what is typed in the search box and searches once typing rests', async () => {
    renderAt();
    await screen.findByRole('list', { name: 'Published articles' });
    const search = screen.getByRole<HTMLInputElement>('searchbox', { name: 'Search articles' });
    fireEvent.change(search, { target: { value: 'refunds' } });
    expect(search.value).toBe('refunds');

    expect(where()).toBe('/erp/knowledge');

    expect(await screen.findByRole('button', { name: 'Clear the search' })).toBeTruthy();
    expect(where()).toBe('/erp/knowledge?q=refunds');
    expect(listEntities).toHaveBeenLastCalledWith(
      'Document',
      expect.objectContaining({ q: 'refunds' }),
    );
  });

  it('keeps the list and leaves focus alone when a refresh fails', async () => {
    renderAt();
    const list = await screen.findByRole('list', { name: 'Published articles' });
    const first = within(list).getByRole('button', { name: /Closing the till/ });
    first.focus();
    listEntities.mockRejectedValueOnce(new Error('The server is down.'));
    act(() => invalidateErpResources('entity:Document:published:'));

    const notice = (await screen.findByText(/Could not load the articles\./)).closest(
      '[role="status"]',
    );
    expect(notice).toBeTruthy();
    expect(document.activeElement).toBe(first);
    expect(within(list).getByRole('button', { name: /Opening the store/ })).toBeTruthy();
  });

  it('moves through the list with j and k and opens the row with Enter', async () => {
    renderAt();
    const list = await screen.findByRole('list', { name: 'Published articles' });
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'j' });
    const second = within(list).getByRole('button', { name: /Opening the store/ });
    expect(second.getAttribute('data-active')).toBe('true');
    expect(second.classList.contains('erp-cursor-row')).toBe(true);

    fireEvent.keyDown(document.body, { key: 'Enter' });
    await waitFor(() => expect(where()).toBe('/erp/knowledge?article=a2'));
    expect(await screen.findByText('Unlock the door')).toBeTruthy();
  });

  it('leaves the list off paper so the article prints across the page', async () => {
    renderAt();
    const list = await screen.findByRole('list', { name: 'Published articles' });
    const listColumn = list.closest('[data-print="hide"]');
    const columns = listColumn?.parentElement;
    expect(columns?.classList.contains('erp-columns')).toBe(true);
    const reader = (await screen.findByRole('heading', { name: 'Closing the till' })).closest(
      '.erp-columns > *',
    );
    expect(reader).toBeTruthy();
    expect(reader).not.toBe(listColumn);
    expect(reader?.className).not.toContain('print:');
  });

  it('starts a new article with n', async () => {
    renderAt();
    await screen.findByRole('list', { name: 'Published articles' });
    expect(
      screen.getByRole('button', { name: 'Write an article' }).getAttribute('aria-keyshortcuts'),
    ).toBe('n');
    fireEvent.keyDown(document.body, { key: 'n' });
    expect(where()).toBe('/erp/knowledge/write');
  });
});
