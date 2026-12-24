// @vitest-environment happy-dom
import { createRef } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { EdgeFunction } from '../lib/functions';
import { FunctionList } from './FunctionList';

const fn = (id: string, name: string, active = true): EdgeFunction => ({
  id,
  name,
  description: '',
  active,
  scriptBody: '',
});

const ROWS = [fn('f1', 'alpha'), fn('f2', 'beta', false)];

function Search() {
  return <output aria-label="Query string">{useLocation().search}</output>;
}

function renderList({
  functions = ROWS,
  total = functions.length,
  error = null,
  onRetry = vi.fn(),
  onCreate,
  url = '/',
}: {
  functions?: readonly EdgeFunction[];
  total?: number;
  error?: string | null;
  onRetry?: () => void;
  onCreate?: () => void;
  url?: string;
} = {}) {
  render(
    <MemoryRouter initialEntries={[url]}>
      <FunctionList
        functions={functions}
        total={total}
        loading={false}
        error={error}
        onRetry={onRetry}
        selectedId=""
        onSelect={vi.fn()}
        onCreate={onCreate}
        listRef={createRef<HTMLUListElement>()}
      />
      <Search />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('FunctionList', () => {
  it('invites a first function when there are none, without claiming the n key twice', () => {
    const onCreate = vi.fn();
    renderList({ functions: [], onCreate });
    expect(screen.getByText('Write your first function')).toBeTruthy();
    const create = screen.getByRole('button', { name: 'New function' });
    expect(create.getAttribute('aria-keyshortcuts')).toBeNull();
    fireEvent.click(create);
    expect(onCreate).toHaveBeenCalledTimes(1);
  });

  it('offers a retry when the first read fails', () => {
    const onRetry = vi.fn();
    renderList({ functions: [], error: 'Server unavailable', onRetry });
    const alert = screen.getByRole('alert');
    expect(within(alert).getByText('Could not load functions')).toBeTruthy();
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it('tells a filtered-out list from an empty one and clears search and status together', async () => {
    renderList();
    fireEvent.click(screen.getByRole('button', { name: /^Off/ }));
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search functions' }), {
      target: { value: 'zzz' },
    });
    expect(screen.getByText('No functions match “zzz”')).toBeTruthy();
    expect(screen.getByText('Try another name or description, or show every status.')).toBeTruthy();
    expect(screen.queryByText('Write your first function')).toBeNull();
    await waitFor(() => expect(screen.getByLabelText('Query string').textContent).toBe('?q=zzz'));

    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    const rows = within(screen.getByRole('list', { name: 'Functions' })).getAllByRole('button');
    expect(rows).toHaveLength(2);
    expect(screen.getByRole('button', { name: /^All/ }).getAttribute('aria-pressed')).toBe('true');
    expect(screen.getByLabelText('Query string').textContent).toBe('');
  });

  it('opens with the search from a shared link', () => {
    renderList({ url: '/?q=bet' });
    const searchbox = screen.getByRole('searchbox', { name: 'Search functions' });
    expect((searchbox as HTMLInputElement).value).toBe('bet');
    const rows = within(screen.getByRole('list', { name: 'Functions' })).getAllByRole('button');
    expect(rows.map((row) => row.dataset['fnId'])).toEqual(['f2']);
  });

  it('says when the workspace has more functions than were read', () => {
    renderList({ total: 140 });
    expect(screen.getByText('Showing 2 of 140 functions')).toBeTruthy();
  });

  it('says a search over a capped read only covers the functions loaded', () => {
    renderList({ total: 140, url: '/?q=zzz' });
    expect(screen.getByText('No functions match “zzz”')).toBeTruthy();
    expect(
      screen.getByText(
        'Search covers only the first 2 functions by name. Try another word, or show every status.',
      ),
    ).toBeTruthy();
  });

  it('keeps the rows and focus when a refresh fails, with a quiet retry', () => {
    const onRetry = vi.fn();
    renderList({ error: 'Server unavailable', onRetry });
    const search = screen.getByRole('searchbox', { name: 'Search functions' });
    search.focus();
    const status = screen
      .getAllByRole('status')
      .find((node) => node.textContent?.includes('Could not load the latest functions.'));
    expect(status?.textContent).toContain('Server unavailable');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(document.activeElement).toBe(search);
    expect(
      within(screen.getByRole('list', { name: 'Functions' })).getAllByRole('button'),
    ).toHaveLength(2);
    fireEvent.click(within(status as HTMLElement).getByRole('button', { name: 'Try again' }));
    expect(onRetry).toHaveBeenCalledTimes(1);
  });

  it('marks the row under the cursor with the kit cursor row', () => {
    renderList();
    const rows = within(screen.getByRole('list', { name: 'Functions' })).getAllByRole('button');
    fireEvent.keyDown(document.body, { key: 'j' });
    expect(rows[0]?.classList.contains('erp-cursor-row')).toBe(true);
    expect(rows[0]?.getAttribute('data-active')).toBe('true');
    expect(document.activeElement).toBe(rows[0]);
    expect(rows[1]?.hasAttribute('data-active')).toBe(false);
  });
});
