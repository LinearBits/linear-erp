// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { RunPage, WorkflowRun } from '../lib/runs';

const mocks = vi.hoisted(() => ({
  page: undefined as RunPage | undefined,
  error: null as string | null,
  nameError: null as string | null,
  reloadNames: vi.fn(),
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const runs = key?.startsWith('workflow:runs:list:') ?? false;
    return {
      data: runs
        ? mocks.page
        : mocks.nameError
          ? undefined
          : [{ id: 'w1', name: 'Invoice reminders' }],
      error: runs ? mocks.error : mocks.nameError,
      errorStatus: null,
      loading: false,
      reload: runs ? mocks.reload : mocks.reloadNames,
      updatedAt: runs && mocks.page ? Date.now() - 180_000 : null,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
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

import RunsPage from './RunsPage';

const RUN: WorkflowRun = {
  id: 'r1',
  workflowId: 'w1',
  workflowName: '',
  status: 'completed',
  error: '',
  mode: 'manual',
  retryOf: '',
  startedAt: '2026-11-30T09:00:00Z',
  endedAt: '2026-11-30T09:00:04Z',
  createdAt: '2026-11-30T09:00:00Z',
  entityType: '',
  entityName: '',
  startedBy: '',
  parameters: null,
  dataHidden: '',
  steps: [],
  definition: [],
};

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function renderPage(at = '/erp/workflow/executions') {
  render(
    <MemoryRouter initialEntries={[at]}>
      <Routes>
        <Route path="/erp/workflow/executions" element={<RunsPage />} />
        <Route path="*" element={null} />
      </Routes>
      <Where />
    </MemoryRouter>,
  );
}

const where = () => screen.getByRole('status', { name: 'Location' }).textContent;

afterEach(() => {
  cleanup();
  mocks.page = undefined;
  mocks.error = null;
  mocks.nameError = null;
  mocks.reloadNames.mockClear();
  mocks.reload.mockClear();
});

describe('RunsPage', () => {
  it('keeps runs readable without inferring deletion from a failed workflow lookup', () => {
    mocks.page = { runs: [RUN], total: 1, page: 1, size: 25 };
    mocks.nameError = 'Directory unavailable';
    renderPage();
    expect(screen.getByText('Workflow unavailable')).toBeTruthy();
    expect(screen.queryByText('Deleted workflow')).toBeNull();
    expect(document.body.textContent).toContain('workflow names and filters');
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(mocks.reloadNames).toHaveBeenCalledOnce();
    expect(mocks.reload).toHaveBeenCalledOnce();
  });

  it('lists the runs with their workflow, times, and when the list was read', () => {
    mocks.page = { runs: [RUN], total: 1, page: 1, size: 25 };
    renderPage();
    const table = screen.getByRole('table', { name: 'Workflow runs' });
    expect(table.textContent).toContain('Invoice reminders');
    expect(table.querySelectorAll('time')).toHaveLength(2);
    expect(table.querySelector('time')?.getAttribute('title')).toBeTruthy();
    expect(screen.getByText('1 run')).toBeTruthy();
    expect(document.body.textContent).toMatch(/Updated 3 min/);
  });

  it('clears the status and workflow filters when they hide every run', () => {
    mocks.page = { runs: [], total: 0, page: 1, size: 25 };
    renderPage('/erp/workflow/executions?status=error&workflow=w1&page=2');
    expect(screen.getByText('No run matches these filters')).toBeTruthy();
    expect(screen.getByText('Try another status or workflow.')).toBeTruthy();
    expect(screen.queryByText('Turn on a workflow to see its runs')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('/erp/workflow/executions');
  });

  it('keeps the test-run switch when the filters clear, and starts a new filter on page one', () => {
    mocks.page = { runs: [RUN], total: 60, page: 2, size: 25 };
    renderPage('/erp/workflow/executions?test=1&page=2');
    fireEvent.click(screen.getByRole('button', { name: 'Failed' }));
    expect(where()).toBe('/erp/workflow/executions?test=1&status=error');
    fireEvent.change(screen.getByRole('combobox', { name: 'Workflow' }), {
      target: { value: 'w1' },
    });
    expect(where()).toBe('/erp/workflow/executions?test=1&status=error&workflow=w1');
    fireEvent.click(screen.getByRole('switch', { name: 'Include test runs' }));
    expect(where()).toBe('/erp/workflow/executions?status=error&workflow=w1');
  });

  it('prints the status, workflow, and test-run filters with the runs', () => {
    mocks.page = { runs: [RUN], total: 1, page: 1, size: 25 };
    renderPage('/erp/workflow/executions?status=error&test=1');
    expect(screen.getByRole('group', { name: 'Filter runs' }).getAttribute('data-print')).toBe(
      'params',
    );
  });

  it('moves between pages through the URL', () => {
    mocks.page = { runs: [RUN], total: 60, page: 1, size: 25 };
    renderPage('/erp/workflow/executions?status=completed');
    const pager = screen.getByRole('navigation', { name: 'Run pages' });
    expect(pager.parentElement?.getAttribute('data-print')).toBeNull();
    fireEvent.click(within(pager).getByRole('button', { name: 'Next page' }));
    expect(where()).toBe('/erp/workflow/executions?status=completed&page=2');
  });

  it('reads an unknown status as every run', () => {
    mocks.page = { runs: [RUN], total: 1, page: 1, size: 25 };
    renderPage('/erp/workflow/executions?status=bogus');
    expect(screen.getByRole('button', { name: 'All' }).getAttribute('aria-pressed')).toBe('true');
  });

  it('keeps the rows on screen when a refresh fails, without taking focus', () => {
    mocks.page = { runs: [RUN], total: 1, page: 1, size: 25 };
    mocks.error = 'Offline';
    renderPage();
    const notice = screen.getByText('Could not load the latest runs. Offline').closest('p');
    if (!notice) throw new Error('no refresh notice');
    expect(notice.getAttribute('role')).toBe('status');
    expect(document.activeElement).toBe(document.body);
    expect(screen.getByRole('table', { name: 'Workflow runs' }).textContent).toContain(
      'Invoice reminders',
    );
    fireEvent.click(within(notice).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });

  it('keeps the first-run empty state with no filters', () => {
    mocks.page = { runs: [], total: 0, page: 1, size: 25 };
    renderPage();
    expect(screen.getByText('Turn on a workflow to see its runs')).toBeTruthy();
  });

  it('shows a failed first read with a retry', () => {
    mocks.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Runs could not be loaded');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });

  it('opens the run under the j cursor with Enter', () => {
    mocks.page = { runs: [RUN, { ...RUN, id: 'r2' }], total: 2, page: 1, size: 25 };
    renderPage();
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(where()).toBe('/erp/workflow/executions/r2');
  });

  it('refreshes every few seconds while a run works, and once a minute while runs only wait', () => {
    vi.useFakeTimers();
    try {
      mocks.page = { runs: [{ ...RUN, status: 'waiting' }], total: 1, page: 1, size: 25 };
      renderPage();
      vi.advanceTimersByTime(50_000);
      expect(mocks.reload).not.toHaveBeenCalled();
      vi.advanceTimersByTime(15_000);
      expect(mocks.reload).toHaveBeenCalledOnce();
      cleanup();
      mocks.reload.mockClear();
      mocks.page = {
        runs: [
          { ...RUN, status: 'waiting' },
          { ...RUN, id: 'r2', status: 'submitted' },
        ],
        total: 2,
        page: 1,
        size: 25,
      };
      renderPage();
      vi.advanceTimersByTime(5_000);
      expect(mocks.reload).toHaveBeenCalledOnce();
    } finally {
      vi.useRealTimers();
    }
  });

  it('opens the last page when the page in the link is past the end', () => {
    mocks.page = { runs: [], total: 60, page: 9, size: 25 };
    renderPage('/erp/workflow/executions?status=completed&page=9');
    expect(where()).toBe('/erp/workflow/executions?status=completed&page=3');
  });

  it('drops the page from the link when there is only one', () => {
    mocks.page = { runs: [], total: 0, page: 9, size: 25 };
    renderPage('/erp/workflow/executions?page=9');
    expect(where()).toBe('/erp/workflow/executions');
  });
});
