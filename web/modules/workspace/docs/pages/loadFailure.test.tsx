// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { loadDoc, loadSearchIndex } from '../lib/content';
import DocReaderPage from './DocReaderPage';
import DocsSearchPage from './DocsSearchPage';

vi.mock('../lib/highlight', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/highlight')>()),
  highlightCode: () => Promise.resolve(null),
}));

vi.mock('../lib/content', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/content')>();
  return {
    ...actual,
    loadDoc: vi.fn(actual.loadDoc),
    loadSearchIndex: vi.fn(actual.loadSearchIndex),
  };
});

afterEach(cleanup);

function open(url: string) {
  return render(
    <MemoryRouter initialEntries={[url]}>
      <Routes>
        <Route path="/erp/docs/read/*" element={<DocReaderPage />} />
        <Route path="/erp/docs/search" element={<DocsSearchPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('docs load failures', () => {
  it('opens an empty search without fetching the document library', () => {
    open('/erp/docs/search');
    expect(screen.getByText('Search the ERP docs')).toBeTruthy();
    expect(loadSearchIndex).not.toHaveBeenCalled();
  });

  it('reader offers to retry a doc that could not be loaded', async () => {
    vi.mocked(loadDoc).mockRejectedValueOnce(new Error('offline'));
    open('/erp/docs/read/linear-erp/backend/architecture');
    const alert = await screen.findByRole('alert');
    expect(within(alert).getByText('Could not load this doc.')).toBeTruthy();
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(await screen.findByRole('navigation', { name: 'On this page' })).toBeTruthy();
    expect(screen.queryByText('Could not load this doc.')).toBeNull();
  });

  it('reader keeps focus in the article when Try again leaves the page', async () => {
    vi.mocked(loadDoc).mockRejectedValueOnce(new Error('offline'));
    open('/erp/docs/read/linear-erp/backend/architecture');
    const alert = await screen.findByRole('alert');
    const retry = within(alert).getByRole('button', { name: 'Try again' });
    retry.focus();
    fireEvent.click(retry);
    const crumbs = screen.getByRole('navigation', { name: 'Doc location' });
    expect(document.activeElement).toBe(within(crumbs).getByRole('link', { name: 'Docs' }));
    expect(await screen.findByRole('navigation', { name: 'On this page' })).toBeTruthy();
  });

  it('search offers to retry an index that could not be built and keeps focus in the field', async () => {
    vi.mocked(loadSearchIndex).mockRejectedValueOnce(new Error('offline'));
    open('/erp/docs/search?q=module');
    const alert = await screen.findByRole('alert');
    expect(within(alert).getByText('Could not build the search index.')).toBeTruthy();
    const retry = within(alert).getByRole('button', { name: 'Try again' });
    retry.focus();
    fireEvent.click(retry);
    expect(document.activeElement).toBe(screen.getByRole('searchbox', { name: 'Search the docs' }));
    expect(await screen.findByRole('list', { name: 'Search results' })).toBeTruthy();
  });
});
