// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { usePageShortcuts } from '@erp/components/pageKeys';
import DocReaderPage from './DocReaderPage';
import DocsHomePage from './DocsHomePage';
import DocsSearchPage from './DocsSearchPage';
import { readDocBookmarks, toggleDocBookmark } from '../lib/knowledgeBridge';

vi.mock('../lib/highlight', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/highlight')>()),
  highlightCode: () => Promise.resolve(null),
}));

afterEach(cleanup);

function Probe() {
  const location = useLocation();
  const navigate = useNavigate();
  const keys = usePageShortcuts();
  return (
    <>
      <span data-testid="address">{location.search}</span>
      <button tabIndex={0} type="button" onClick={() => void navigate(-1)}>
        Go back
      </button>
      <ul aria-label="Page shortcuts">
        {keys.map(({ key, label }) => (
          <li key={key}>{`${key}: ${label}`}</li>
        ))}
      </ul>
    </>
  );
}

function open(url: string) {
  const normalized = url.startsWith('/erp/') ? url : `/erp${url}`;
  return render(
    <MemoryRouter initialEntries={[normalized]}>
      <Probe />
      <Routes>
        <Route path="/erp/docs" element={<DocsHomePage />} />
        <Route path="/erp/docs/read/*" element={<DocReaderPage />} />
        <Route path="/erp/docs/search" element={<DocsSearchPage />} />
      </Routes>
    </MemoryRouter>,
  );
}

describe('docs pages render without a backend', () => {
  it('finds saved pages by path, sorts them and restores a removed bookmark', () => {
    const first = 'linear-erp/backend/architecture';
    const second = 'linear-erp/backend/intro';
    toggleDocBookmark(first);
    toggleDocBookmark(second);
    try {
      open('/erp/docs');
      const list = screen.getByRole('list', { name: 'Saved docs' });
      expect(within(list).getAllByRole('link')[0]?.textContent).toBe('Backend Documentation');
      fireEvent.change(screen.getByLabelText('Sort saved docs'), { target: { value: 'title' } });
      expect(within(list).getAllByRole('link')[0]?.textContent).toBe('Backend Architecture');
      fireEvent.change(screen.getByLabelText('Find saved docs'), { target: { value: '/intro' } });
      expect(within(list).getAllByRole('link')).toHaveLength(1);
      fireEvent.click(
        screen.getByRole('button', { name: 'Remove Backend Documentation from saved docs' }),
      );
      expect(readDocBookmarks().has(second)).toBe(false);
      fireEvent.click(screen.getByRole('button', { name: 'Undo' }));
      expect(readDocBookmarks().has(second)).toBe(true);
    } finally {
      for (const id of [first, second]) if (readDocBookmarks().has(id)) toggleDocBookmark(id);
    }
  });

  it('home lists every section group without a blog', () => {
    open('/erp/docs');
    expect(screen.getByRole('heading', { name: 'Linear ERP Documentation' })).toBeTruthy();
    expect(screen.getByRole('heading', { level: 2, name: 'Linear ERP' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Architecture & modules' }).getAttribute('href')).toBe(
      '/erp/docs/read/linear-erp/backend/intro',
    );
    expect(screen.getByRole('link', { name: 'API, entities & rules' }).getAttribute('href')).toBe(
      '/erp/docs/read/api-reference/http-api-surface',
    );
    expect(screen.queryByRole('link', { name: /blog/i })).toBeNull();
  });

  it('reader shows the doc, its section tree, contents, and previous/next', async () => {
    open('/docs/read/linear-erp/backend/architecture');
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Backend Architecture' }),
    ).toBeTruthy();
    const tree = screen.getByRole('navigation', { name: 'Docs in this section' });
    expect(within(tree).getByRole('link', { current: 'page' }).textContent).toBe(
      'Backend Architecture',
    );
    const toc = await screen.findByRole('navigation', { name: 'On this page' });
    expect(within(toc).getByRole('link', { name: 'The Modules Directory' })).toBeTruthy();
    const more = screen.getByRole('navigation', { name: 'More docs' });
    expect(within(more).getByRole('link', { name: /Previous Backend Documentation/ })).toBeTruthy();
    expect(within(more).getByRole('link', { name: /^Next / })).toBeTruthy();
  });

  it('filters headings, advances to the next section and exposes a link to the current section', async () => {
    open('/docs/read/linear-erp/backend/architecture');
    const toc = await screen.findByRole('navigation', { name: 'On this page' });
    const outline = within(toc);
    const field = outline.getByLabelText('Find a heading');
    fireEvent.change(field, { target: { value: 'modules directory' } });
    expect(outline.getAllByRole('link')).toHaveLength(1);
    expect(outline.getByRole('link', { name: 'The Modules Directory' })).toBeTruthy();
    fireEvent.change(field, { target: { value: 'missing heading' } });
    expect(outline.getByText('No matching headings')).toBeTruthy();
    fireEvent.change(field, { target: { value: '' } });
    const next = await outline.findByRole('button', { name: 'Next section' });
    expect(screen.getByRole('button', { name: /Copy link to/ })).toBeTruthy();
    const before = outline.getByRole('link', { current: 'location' });
    fireEvent.click(next);
    expect(outline.getByRole('link', { current: 'location' })).not.toBe(before);
  });

  it('reader expands nested categories down to the open doc', async () => {
    open('/docs/read/linear-erp/backend/modules/pos');
    expect(await screen.findByRole('heading', { level: 1, name: 'POS Module' })).toBeTruthy();
    expect(screen.getByRole('button', { name: /Backend/, expanded: true })).toBeTruthy();
    expect(screen.getByRole('button', { name: /Modules/, expanded: true })).toBeTruthy();
    expect(screen.getByRole('button', { name: /Frontend/, expanded: false })).toBeTruthy();
  });

  it('reader sends retired and empty paths on and explains unknown ones', async () => {
    open('/docs/read/getting-started/ecosystem-map');
    expect(await screen.findByRole('heading', { name: 'Linear ERP Documentation' })).toBeTruthy();
    cleanup();
    open('/docs/read/linear-asset/intro');
    expect(await screen.findByRole('heading', { name: 'Linear ERP Documentation' })).toBeTruthy();
    cleanup();
    open('/docs/read/');
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Backend Documentation' }),
    ).toBeTruthy();
    cleanup();
    open('/docs/read/linear-erp/backend/modules/expenses');
    expect(await screen.findByRole('heading', { level: 1, name: 'Finance Module' })).toBeTruthy();
    cleanup();
    open('/docs/read/no/such/doc');
    expect(screen.getByText('There is no doc at this address')).toBeTruthy();
  });

  it('search finds docs by text and opens the matching section', async () => {
    open('/docs/search?q=goroutines');
    const hit = await screen.findByRole('link', { name: /Backend Architecture/ });
    expect(hit.getAttribute('href')).toMatch(
      /^\/erp\/docs\/read\/linear-erp\/backend\/architecture#/,
    );
    expect(screen.getByRole('status').textContent).toMatch(/result/);
    expect(screen.queryByRole('group', { name: 'Search in' })).toBeNull();
  });

  it('home switches between cards and a list and can show every page', () => {
    open('/erp/docs');
    const everyPage = screen.getByRole('switch', { name: 'Every page' });
    expect(screen.queryAllByRole('link', { name: /All \d+ pages/ }).length).toBeGreaterThan(0);
    fireEvent.click(everyPage);
    expect(screen.queryAllByRole('link', { name: /All \d+ pages/ })).toHaveLength(0);
    fireEvent.click(everyPage);
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    expect(screen.queryByRole('switch', { name: 'Every page' })).toBeNull();
    const sections = screen.getByRole('list', { name: 'Linear ERP sections' });
    expect(
      within(sections)
        .getByRole('link', { name: /Architecture & modules/ })
        .getAttribute('href'),
    ).toBe('/erp/docs/read/linear-erp/backend/intro');
    fireEvent.click(screen.getByRole('button', { name: 'Cards' }));
  });

  it('search can group results by section and hide snippets', async () => {
    open('/docs/search?q=module');
    await screen.findAllByRole('link', { name: /Module/ });
    expect(screen.queryByRole('heading', { level: 2, name: /Architecture & modules/ })).toBeNull();
    fireEvent.click(screen.getByRole('switch', { name: 'By section' }));
    expect(screen.getAllByRole('heading', { level: 2 }).length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole('switch', { name: 'By section' }));
    const snippets = screen.getByRole('switch', { name: 'Snippets' });
    expect(document.querySelector('mark')).toBeTruthy();
    fireEvent.click(snippets);
    expect(document.querySelector('mark')).toBeNull();
    fireEvent.click(snippets);
  });

  it('reader hides and restores its sidebar and page outline', async () => {
    open('/docs/read/linear-erp/backend/architecture');
    await screen.findByRole('navigation', { name: 'On this page' });
    fireEvent.click(screen.getByRole('button', { name: 'Hide page outline' }));
    expect(screen.queryByRole('navigation', { name: 'On this page' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Show page outline' }));
    expect(screen.getByRole('navigation', { name: 'On this page' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Hide sidebar' }));
    const show = screen.getByRole('button', { name: 'Show sidebar' });
    expect(show.getAttribute('aria-expanded')).toBe('false');
    fireEvent.click(show);
    expect(screen.queryByRole('button', { name: 'Show sidebar' })).toBeNull();
  });

  it('reader hands focus to the counterpart pane toggle and back to Contents', async () => {
    open('/docs/read/linear-erp/backend/architecture');
    const toc = await screen.findByRole('navigation', { name: 'On this page' });
    const hide = screen.getByRole('button', { name: 'Hide page outline' });
    expect(hide.getAttribute('aria-controls')).toBe(toc.id);
    fireEvent.click(hide);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Show page outline' }));
    fireEvent.click(screen.getByRole('button', { name: 'Show page outline' }));
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Hide page outline' }));

    const contents = screen.getByRole('button', { name: 'Contents' });
    fireEvent.click(contents);
    expect(contents.getAttribute('aria-expanded')).toBe('true');
    const close = screen.getByRole('button', { name: 'Close contents' });
    const drawer = close.closest('aside');
    if (drawer) Object.defineProperty(drawer, 'checkVisibility', { value: () => false });
    close.focus();
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(contents.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(contents);
  });

  it('reader leaves focus on a sidebar link that stays on screen when Contents closes', async () => {
    open('/docs/read/linear-erp/backend/architecture');
    await screen.findByRole('navigation', { name: 'On this page' });
    const contents = screen.getByRole('button', { name: 'Contents' });
    fireEvent.click(contents);
    const tree = screen.getByRole('navigation', { name: 'Docs in this section' });
    const link = within(tree).getByRole('link', { current: 'page' });
    link.focus();
    fireEvent.keyDown(window, { key: 'Escape' });
    expect(contents.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(link);
  });

  it('reader returns focus to the docked sidebar when Contents is hidden on a wide screen', async () => {
    open('/docs/read/linear-erp/backend/architecture');
    await screen.findByRole('navigation', { name: 'On this page' });
    const contents = screen.getByRole('button', { name: 'Contents' });
    fireEvent.click(contents);
    Object.defineProperty(contents, 'checkVisibility', { value: () => false });
    fireEvent.click(screen.getByRole('button', { name: 'Close contents' }));
    expect(contents.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Hide sidebar' }));
  });

  it('search moves a result cursor with the arrow keys from the search field', async () => {
    open('/docs/search?q=module');
    const results = await screen.findByRole('list', { name: 'Search results' });
    const box = screen.getByRole('searchbox', { name: 'Search the docs' });
    expect(box.getAttribute('aria-describedby')).toBe(screen.getByRole('status').id);
    const links = within(results).getAllByRole('link');
    expect(links.length).toBeGreaterThan(1);
    expect(links[0]?.getAttribute('aria-current')).toBe('true');
    fireEvent.keyDown(box, { key: 'ArrowDown' });
    expect(links[1]?.getAttribute('aria-current')).toBe('true');
    expect(links[0]?.getAttribute('aria-current')).toBeNull();
  });

  it('search moves the cursor with j and k and opens it with Enter outside the field', async () => {
    open('/docs/search?q=module');
    const results = await screen.findByRole('list', { name: 'Search results' });
    const links = within(results).getAllByRole('link');
    screen.getByRole('searchbox', { name: 'Search the docs' }).blur();
    fireEvent.keyDown(document.body, { key: 'j' });
    expect(links[1]?.getAttribute('aria-current')).toBe('true');
    fireEvent.keyDown(document.body, { key: 'k' });
    fireEvent.keyDown(document.body, { key: 'j' });
    const target = links[1]?.getAttribute('href')?.split('#')[0];
    fireEvent.keyDown(document.body, { key: 'Enter' });
    const tree = await screen.findByRole('navigation', { name: 'Docs in this section' });
    expect(within(tree).getByRole('link', { current: 'page' }).getAttribute('href')).toBe(target);
  });

  it('search says when the result list is cut short and shows the total count', async () => {
    open('/docs/search?q=the');
    await screen.findByRole('list', { name: 'Search results' });
    const status = screen.getByRole('status').textContent ?? '';
    const match = /^Showing 60 of (\d+) results$/.exec(status);
    expect(match).toBeTruthy();
    expect(screen.getByRole('heading', { level: 2, name: /Results/ }).textContent).toContain(
      match![1],
    );
  });

  it('pages through results and starts again at the first result when scope changes', async () => {
    open('/docs/search?q=the');
    const list = await screen.findByRole('list', { name: 'Search results' });
    const first = within(list).getAllByRole('link')[0]?.getAttribute('href');
    fireEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(screen.getByTestId('address').textContent).toContain('page=2');
    expect(within(list).getAllByRole('link')[0]?.getAttribute('href')).not.toBe(first);
    expect(screen.getByRole('status').textContent).toMatch(/^61–/);
    fireEvent.click(screen.getByRole('switch', { name: 'Titles and headings only' }));
    expect(screen.getByTestId('address').textContent).not.toContain('page=');
    expect(screen.getByTestId('address').textContent).toContain('scope=headings');
  });

  it('shares exact-phrase searches through the address', async () => {
    open('/docs/search?q=backend+architecture');
    await screen.findByRole('list', { name: 'Search results' });
    fireEvent.click(screen.getByRole('switch', { name: 'Exact phrase' }));
    expect(screen.getByTestId('address').textContent).toContain('phrase=1');
    expect(screen.getByRole('link', { name: /Backend Architecture/, current: true })).toBeTruthy();
  });

  it('search with no hits offers to clear the search and returns focus to the field', async () => {
    open('/docs/search?q=zzqxwvnomatch');
    expect(await screen.findByText('No matches for “zzqxwvnomatch”')).toBeTruthy();
    expect(screen.getByRole('status').textContent).toBe('0 results');
    const clear = screen.getAllByRole('button', { name: 'Clear search' });
    fireEvent.click(clear[clear.length - 1] as HTMLElement);
    const box = screen.getByRole('searchbox', { name: 'Search the docs' });
    expect((box as HTMLInputElement).value).toBe('');
    expect(document.activeElement).toBe(box);
    expect(await screen.findByText('Search the ERP docs')).toBeTruthy();
  });

  it('search lists its labelled keys for the shortcuts sheet', async () => {
    open('/docs/search?q=module');
    await screen.findByRole('list', { name: 'Search results' });
    const keys = within(screen.getByRole('list', { name: 'Page shortcuts' }));
    expect(keys.getByText('j: Highlight the next result')).toBeTruthy();
    expect(keys.getByText('k: Highlight the previous result')).toBeTruthy();
    expect(keys.getByText('Enter: Open the highlighted result')).toBeTruthy();
  });

  it('search filters as you type and writes the query to the address once typing rests', async () => {
    open('/docs/search?q=module');
    await screen.findByRole('list', { name: 'Search results' });
    const box = screen.getByRole('searchbox', { name: 'Search the docs' });
    fireEvent.change(box, { target: { value: 'goroutines' } });
    expect((box as HTMLInputElement).value).toBe('goroutines');
    const address = screen.getByTestId('address');
    expect(address.textContent).toBe('?q=module');
    await waitFor(() => expect(address.textContent).toBe('?q=goroutines'));
    expect(await screen.findByRole('link', { name: /Backend Architecture/ })).toBeTruthy();
  });

  it('search keeps the typed query for Back when Enter opens a result before typing rests', async () => {
    open('/docs/search?q=module');
    await screen.findByRole('list', { name: 'Search results' });
    const box = screen.getByRole('searchbox', { name: 'Search the docs' });
    fireEvent.change(box, { target: { value: 'goroutines' } });
    await screen.findByRole('link', { name: /Backend Architecture/ });
    expect(screen.getByTestId('address').textContent).toBe('?q=module');
    fireEvent.keyDown(box, { key: 'Enter' });
    await screen.findByRole('navigation', { name: 'Docs in this section' });
    fireEvent.click(screen.getByRole('button', { name: 'Go back' }));
    const again = await screen.findByRole('searchbox', { name: 'Search the docs' });
    expect((again as HTMLInputElement).value).toBe('goroutines');
    expect(screen.getByTestId('address').textContent).toBe('?q=goroutines');
  });

  it('reader opens search with the slash key', async () => {
    open('/docs/read/linear-erp/backend/architecture');
    await screen.findByRole('navigation', { name: 'On this page' });
    expect(screen.getByRole('link', { name: 'Search' }).getAttribute('aria-keyshortcuts')).toBe(
      '/',
    );
    expect(
      within(screen.getByRole('list', { name: 'Page shortcuts' })).getByText('/: Search the docs'),
    ).toBeTruthy();
    fireEvent.keyDown(document.body, { key: '/' });
    expect(await screen.findByRole('searchbox', { name: 'Search the docs' })).toBeTruthy();
  });
});
