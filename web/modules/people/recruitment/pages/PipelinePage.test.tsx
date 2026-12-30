// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { Application } from '../lib/pipeline';

const APPS = 'entity:JobApplication:pipeline:open';
const POSTINGS = 'entity:JobPosting:recruitment-all';

const state = vi.hoisted(() => ({
  failing: new Set<string>(),
  reloads: new Map<string, ReturnType<typeof vi.fn>>(),
  fixtures: new Map<string, unknown>(),
}));
const client = vi.hoisted(() => ({
  updateEntity: vi.fn(() => Promise.resolve({})),
  callErpFunction: vi.fn(() => Promise.resolve({})),
  listEntities: vi.fn(),
  erpRequest: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => client);
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const failed = key !== null && state.failing.has(key);
    let reload = state.reloads.get(key ?? '');
    if (!reload) {
      reload = vi.fn();
      state.reloads.set(key ?? '', reload);
    }
    return {
      data: key && !failed ? state.fixtures.get(key) : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      updatedAt: failed ? null : Date.now(),
      reload,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ title, children }: { readonly title: string; readonly children: ReactNode }) => (
    <section aria-label={title}>{children}</section>
  ),
}));

import PipelinePage from './PipelinePage';

function app(id: string, candidate: string, status: Application['status']): Application {
  return {
    id,
    candidate,
    email: `${id}@example.com`,
    postingId: 'p1',
    status,
    appliedDate: null,
    createdAt: '',
    updatedAt: '',
    fromLinearJobs: false,
    jobsHref: null,
  };
}

const DEFAULT_ROWS = [app('a1', 'Ada Lovelace', 'applied'), app('a2', 'Bo Chen', 'screening')];

function seed(rows: readonly Application[]) {
  const sample = { rows, total: rows.length };
  state.fixtures.set(APPS, sample);
  state.fixtures.set('entity:JobApplication:pipeline:all', sample);
  state.fixtures.set(POSTINGS, [
    {
      id: 'p1',
      name: 'Backend engineer',
      department: '',
      location: '',
      status: 'active',
      postedDate: null,
      closingDate: null,
    },
  ]);
}

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function renderPipeline(url = '/erp/recruitment/pipeline', rows = DEFAULT_ROWS) {
  seed(rows);
  render(
    <MemoryRouter initialEntries={[url]}>
      <PipelinePage />
      <Search />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  state.failing.clear();
  state.reloads.clear();
  state.fixtures.clear();
  vi.clearAllMocks();
  vi.restoreAllMocks();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('PipelinePage', () => {
  it('filters by application source and clears it with the other filters', () => {
    renderPipeline('/erp/recruitment/pipeline?source=jobs', [
      { ...app('a1', 'Ada Lovelace', 'applied'), fromLinearJobs: true },
      app('a2', 'Bo Chen', 'applied'),
    ]);
    expect(screen.getByRole('link', { name: 'Ada Lovelace' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Bo Chen' })).toBeNull();
    fireEvent.change(screen.getByRole('combobox', { name: 'Application source' }), {
      target: { value: 'other' },
    });
    expect(screen.getByRole('link', { name: 'Bo Chen' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Ada Lovelace' })).toBeNull();
  });

  it('reorders candidates inside a stage without changing their stage', () => {
    renderPipeline('/erp/recruitment/pipeline', [
      { ...app('a1', 'Ada Lovelace', 'applied'), createdAt: '2026-12-02T10:00:00Z' },
      { ...app('a2', 'Bo Chen', 'applied'), createdAt: '2026-12-01T10:00:00Z' },
    ]);
    fireEvent.change(screen.getByRole('combobox', { name: 'Order candidates' }), {
      target: { value: 'oldest' },
    });
    expect(screen.getByTestId('search').textContent).toContain('sort=oldest');
    const board = within(screen.getByRole('listitem', { name: 'Applied: 2' }));
    expect(board.getAllByRole('link').map((link) => link.textContent)).toEqual([
      'Bo Chen',
      'Ada Lovelace',
    ]);
    expect(client.updateEntity).not.toHaveBeenCalled();
  });

  it('copies the candidate email without opening a new interview', () => {
    const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    renderPipeline();
    fireEvent.click(screen.getByRole('button', { name: 'Copy email for Ada Lovelace' }));
    expect(write).toHaveBeenCalledWith('a1@example.com');
    expect(client.erpRequest).not.toHaveBeenCalled();
  });

  it('lays the candidates out by stage', () => {
    renderPipeline();
    const board = screen.getByRole('list', { name: 'Applications by stage' });
    expect(within(board).getByRole('link', { name: 'Ada Lovelace' })).toBeTruthy();
    expect(within(board).getByRole('link', { name: 'Bo Chen' })).toBeTruthy();
    expect(screen.getByText('2 candidates')).toBeTruthy();
  });

  it('keeps the search in the URL and clears search and opening together', () => {
    renderPipeline('/erp/recruitment/pipeline?view=all&opening=p1&q=zzz');
    expect(
      (screen.getByRole('searchbox', { name: 'Find a candidate' }) as HTMLInputElement).value,
    ).toBe('zzz');
    expect(screen.getByText('No matches for “zzz”')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByTestId('search').textContent).toBe('?view=all');
  });

  it('filters as you type and writes the search to the URL once typing rests', async () => {
    renderPipeline();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a candidate' }), {
      target: { value: 'Bo' },
    });
    expect(screen.queryByRole('link', { name: 'Ada Lovelace' })).toBeNull();
    expect(screen.getByRole('link', { name: 'Bo Chen' })).toBeTruthy();
    await waitFor(() => expect(screen.getByTestId('search').textContent).toBe('?q=Bo'));
  });

  it('names the pipeline in the no-match state when only the opening filters it out', () => {
    renderPipeline('/erp/recruitment/pipeline?opening=p2');
    expect(screen.getByText('No candidates match')).toBeTruthy();
    expect(screen.getByText('Try another name or email, or show every opening.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByTestId('search').textContent).toBe('');
  });

  it('retries a failed read from the failure card', () => {
    state.failing.add(APPS);
    renderPipeline();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Applications could not load');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(state.reloads.get(APPS)).toHaveBeenCalledTimes(1);
  });

  it('moves a card from its menu and keeps focus on it in the new column', async () => {
    renderPipeline();
    const ada = screen.getByRole('link', { name: 'Ada Lovelace' }).closest('li');
    fireEvent.change(
      within(ada as HTMLElement).getByRole('combobox', { name: 'Move to another stage' }),
      { target: { value: 'interview' } },
    );
    const move = within(ada as HTMLElement).getByRole('button', { name: 'Move' });
    move.focus();
    fireEvent.click(move);

    await waitFor(() =>
      expect(client.updateEntity).toHaveBeenCalledWith(
        'JobApplication',
        'a1',
        { status: 'interview' },
        undefined,
      ),
    );
    const column = screen.getByRole('listitem', { name: 'Interview: 1' });
    const card = within(column).getByRole('link', { name: 'Ada Lovelace' });
    expect(document.activeElement).toBe(card);
  });

  it('asks before hiring with a primary button, then keeps focus on the hired card', async () => {
    renderPipeline('/erp/recruitment/pipeline', [
      app('a3', 'Cy Park', 'offer'),
      app('a4', 'Di Ng', 'offer'),
    ]);
    const cy = screen.getByRole('link', { name: 'Cy Park' }).closest('li') as HTMLElement;
    fireEvent.change(within(cy).getByRole('combobox', { name: 'Move to another stage' }), {
      target: { value: 'hired' },
    });
    const move = within(cy).getByRole('button', { name: 'Move' });
    move.focus();
    fireEvent.click(move);

    const dialog = screen.getByRole('alertdialog', { name: 'Hire Cy Park?' });
    const hire = within(dialog).getByRole('button', { name: 'Hire' });
    expect(hire.classList.contains('shared-btn--primary')).toBe(true);
    fireEvent.click(hire);

    await waitFor(() =>
      expect(client.callErpFunction).toHaveBeenCalledWith('hireApplicant', { id: 'a3' }),
    );
    await waitFor(() => expect(screen.queryByRole('alertdialog')).toBeNull());
    const column = screen.getByRole('listitem', { name: 'Hired: 1' });
    await waitFor(() =>
      expect(document.activeElement).toBe(within(column).getByRole('link', { name: 'Cy Park' })),
    );
  });

  it('keeps the danger button for a rejection', () => {
    renderPipeline();
    const ada = screen.getByRole('link', { name: 'Ada Lovelace' }).closest('li') as HTMLElement;
    fireEvent.change(within(ada).getByRole('combobox', { name: 'Move to another stage' }), {
      target: { value: 'rejected' },
    });
    fireEvent.click(within(ada).getByRole('button', { name: 'Move' }));
    const dialog = screen.getByRole('alertdialog', { name: 'Reject Ada Lovelace?' });
    expect(
      within(dialog)
        .getByRole('button', { name: 'Reject' })
        .classList.contains('shared-btn--danger'),
    ).toBe(true);
  });
});
