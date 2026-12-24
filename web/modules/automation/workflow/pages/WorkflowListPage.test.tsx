// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { WorkflowSummary } from '../lib/workflowApi';

const mocks = vi.hoisted(() => ({
  rows: undefined as readonly WorkflowSummary[] | undefined,
  error: null as string | null,
  reload: vi.fn(),
  deleteWorkflow: vi.fn(),
  createWorkflow: vi.fn(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({
    data: mocks.rows,
    error: mocks.error,
    errorStatus: null,
    loading: false,
    reload: mocks.reload,
    updatedAt: mocks.rows ? Date.now() - 120_000 : null,
  }),
}));
vi.mock('../lib/workflowApi', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../lib/workflowApi')>()),
  deleteWorkflow: mocks.deleteWorkflow,
  createWorkflow: mocks.createWorkflow,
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

import WorkflowListPage from './WorkflowListPage';

const ROW: WorkflowSummary = {
  id: 'w1',
  name: 'Invoice reminders',
  description: 'Mails customers before an invoice falls due',
  enabled: true,
  trigger: 'schedule',
  updatedAt: '2026-11-30T09:00:00Z',
  canChange: true,
  canShare: true,
  lastRunStatus: 'completed',
};
const OTHER: WorkflowSummary = { ...ROW, id: 'w2', name: 'Low stock alert', enabled: false };

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function page(at: string) {
  return (
    <MemoryRouter initialEntries={[at]}>
      <Routes>
        <Route path="/erp/workflow" element={<WorkflowListPage />} />
        <Route path="*" element={null} />
      </Routes>
      <Where />
    </MemoryRouter>
  );
}

function renderPage(at = '/erp/workflow') {
  const view = render(page(at));
  return () => view.rerender(page(at));
}

const where = () => screen.getByRole('status', { name: 'Location' }).textContent;

afterEach(() => {
  cleanup();
  mocks.rows = undefined;
  mocks.error = null;
  mocks.reload.mockClear();
  mocks.deleteWorkflow.mockReset();
  mocks.createWorkflow.mockReset();
});

describe('WorkflowListPage', () => {
  it('lists the workflows with how many are shown and when they were read', () => {
    mocks.rows = [ROW, OTHER];
    renderPage();
    const table = screen.getByRole('table', { name: 'Workflows' });
    expect(table.textContent).toContain('Invoice reminders');
    expect(table.querySelector('time')?.getAttribute('dateTime')).toBe('2026-11-30T09:00:00.000Z');
    expect(screen.getByText('2 workflows')).toBeTruthy();
    expect(document.body.textContent).toMatch(/Updated 2 min/);
  });

  it('keeps the search in the URL and offers a way out when it hides every workflow', () => {
    mocks.rows = [ROW];
    renderPage('/erp/workflow?q=zzz&state=off');
    expect(screen.getByText('No matches for “zzz”')).toBeTruthy();
    expect(screen.queryByText('Create your first workflow')).toBeNull();
    expect(screen.getByText('Showing 0 of 1 workflow')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(where()).toBe('/erp/workflow');
    const search = screen.getByRole('searchbox', { name: 'Search workflows' });
    expect((search as HTMLInputElement).value).toBe('');
    expect(document.activeElement).toBe(search);
  });

  it('prints the search and the state filter with the list', () => {
    mocks.rows = [ROW];
    renderPage('/erp/workflow?q=invoice&state=off');
    expect(screen.getByRole('group', { name: 'Find workflows' }).getAttribute('data-print')).toBe(
      'params',
    );
    const search = screen.getByRole('searchbox', { name: 'Search workflows' });
    expect(search.closest('[data-print-text]')?.getAttribute('data-print-text')).toBe(
      'Search: “invoice”',
    );
  });

  it('names the state filter when it alone hides every workflow', () => {
    mocks.rows = [ROW];
    renderPage('/erp/workflow?state=off');
    expect(screen.getByText('No workflow matches this filter')).toBeTruthy();
    expect(screen.getByText('Try another name or state.')).toBeTruthy();
  });

  it('filters as the search is typed and writes it to the URL once typing rests', async () => {
    mocks.rows = [ROW, OTHER];
    renderPage();
    const search = screen.getByRole('searchbox', { name: 'Search workflows' });
    fireEvent.change(search, { target: { value: 'low' } });
    expect((search as HTMLInputElement).value).toBe('low');
    expect(screen.getByText('Showing 1 of 2 workflows')).toBeTruthy();
    expect(where()).toBe('/erp/workflow');
    await waitFor(() => expect(where()).toBe('/erp/workflow?q=low'));
  });

  it('keeps the rows when a refresh fails, and says so without taking focus', () => {
    mocks.rows = [ROW];
    mocks.error = 'Offline';
    renderPage();
    const notice = screen.getByText('Could not load the latest workflows. Offline').closest('p');
    if (!notice) throw new Error('no refresh notice');
    expect(notice.getAttribute('role')).toBe('status');
    expect(document.activeElement).toBe(document.body);
    expect(screen.getByRole('table', { name: 'Workflows' }).textContent).toContain(
      'Invoice reminders',
    );
    fireEvent.click(within(notice).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });

  it('shows New workflow as busy while the workflow is created, then opens it', async () => {
    mocks.rows = [ROW];
    let answer: (doc: { readonly id: string }) => void = () => undefined;
    mocks.createWorkflow.mockReturnValue(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    renderPage();
    const create = screen.getByRole('button', { name: 'New workflow' });
    fireEvent.click(create);
    expect(create.getAttribute('aria-busy')).toBe('true');
    expect(create.getAttribute('aria-keyshortcuts')).toBeNull();
    await act(async () => {
      answer({ id: 'w9' });
    });
    expect(where()).toBe('/erp/workflow/canvas/w9');
  });

  it('sorts by name from the column header and keeps the order in the URL', () => {
    mocks.rows = [ROW, OTHER];
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: /^Name/ }));
    expect(where()).toBe('/erp/workflow?sort=name');
    const header = screen.getByRole('columnheader', { name: /Name/ });
    expect(header.getAttribute('aria-sort')).toBe('ascending');
    const keys = [...screen.getByRole('table').querySelectorAll('tbody tr')].map((tr) =>
      tr.getAttribute('data-row-key'),
    );
    expect(keys).toEqual(['w1', 'w2']);
    fireEvent.click(screen.getByRole('button', { name: /^Name/ }));
    expect(where()).toBe('/erp/workflow?sort=-name');
    const reversed = [...screen.getByRole('table').querySelectorAll('tbody tr')].map((tr) =>
      tr.getAttribute('data-row-key'),
    );
    expect(reversed).toEqual(['w2', 'w1']);
  });

  it('keeps the first-run empty state when there are no workflows at all', () => {
    mocks.rows = [];
    renderPage();
    expect(screen.getByText('Create your first workflow')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Start from a template' })).toBeTruthy();
  });

  it('shows a failed first read as a card with a retry', () => {
    mocks.error = 'Offline';
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Workflows could not be loaded');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(mocks.reload).toHaveBeenCalled();
  });

  it('names the n shortcut and opens a workflow with j and Enter', () => {
    mocks.rows = [ROW, OTHER];
    renderPage();
    expect(
      screen.getByRole('button', { name: 'New workflow' }).getAttribute('aria-keyshortcuts'),
    ).toBe('n');
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'j' });
    const active = screen.getByRole('table').querySelector('tr[data-active="true"]');
    expect(active?.getAttribute('data-row-key')).toBe('w2');
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(where()).toBe('/erp/workflow/canvas/w2');
  });

  it('moves focus to the next workflow once a deleted one leaves the list', async () => {
    mocks.rows = [ROW, OTHER];
    mocks.deleteWorkflow.mockResolvedValue(undefined);
    const rerender = renderPage();
    const remove = screen.getByRole('button', { name: 'Delete Invoice reminders' });
    remove.focus();
    fireEvent.click(remove);
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Delete workflow' }));
    });
    expect(mocks.deleteWorkflow).toHaveBeenCalledWith('w1');
    mocks.rows = [OTHER];
    rerender();
    expect(document.activeElement?.getAttribute('data-row-key')).toBe('w2');
  });

  // An editor collaborator may change a workflow, but every sharing change is refused to them.
  it('offers Share only on the workflows the caller may share', () => {
    mocks.rows = [ROW, { ...OTHER, canShare: false }];
    renderPage();
    expect(screen.getByRole('button', { name: 'Share Invoice reminders' })).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Share Low stock alert' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Delete Low stock alert' })).toBeTruthy();
  });
});
