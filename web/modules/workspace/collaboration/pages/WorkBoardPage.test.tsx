// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const tasks = {
  items: [
    {
      id: 't1',
      title: 'Write the brief',
      status: 'todo',
      priority: 'medium',
      assigned_to: 'u1',
      assigned_to_name: 'Mona',
      due_at: '2001-01-01',
    },
    { id: 't2', title: 'Book the venue', status: 'in_progress', priority: 'high' },
  ],
  total: 2,
};

const state = { projectsFail: false, tasksRefreshFail: false };
const reloadProjects = vi.fn();

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) =>
    key?.startsWith('entity:Project:')
      ? state.projectsFail
        ? { data: undefined, loading: false, error: 'The server is away.', reload: reloadProjects }
        : {
            data: { items: [{ id: 'p1', name: 'Launch', status: 'active' }], total: 1 },
            loading: false,
            error: null,
            reload: vi.fn(),
          }
      : key?.startsWith('entity:Comment:')
        ? { data: { items: [], total: 0 }, loading: false, error: null, reload: vi.fn() }
        : {
            data: tasks,
            loading: false,
            error: state.tasksRefreshFail ? 'The server is away.' : null,
            reload: vi.fn(),
            updatedAt: Date.now(),
          },
}));
vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpCurrentWorkspace: () => ({ erpUserId: 'u1' }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
  useErpBootstrap: () => ({ data: undefined }),
}));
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

import WorkBoardPage from './WorkBoardPage';

afterEach(() => {
  cleanup();
  state.projectsFail = false;
  state.tasksRefreshFail = false;
  reloadProjects.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  const location = useLocation();
  const navigate = useNavigate();
  return (
    <>
      <output data-testid="search">{location.search}</output>
      <output data-testid="path">{location.pathname}</output>
      <button tabIndex={0} type="button" onClick={() => void navigate('?task=t2')}>
        Go to t2
      </button>
    </>
  );
}

function renderAt(url: string) {
  render(
    <MemoryRouter initialEntries={[url]}>
      <WorkBoardPage />
      <Search />
    </MemoryRouter>,
  );
}

const projectPicker = () => screen.getByRole<HTMLSelectElement>('combobox', { name: 'Project' });

describe('WorkBoardPage', () => {
  it('keeps a way back to all work when the projects fail on a narrowed board', () => {
    state.projectsFail = true;
    renderAt('/erp/collaboration/board?project=p1');

    expect(projectPicker().value).toBe('p1');
    expect(screen.getByRole('option', { name: 'This project' })).toBeTruthy();
    const retry = screen.getByRole('button', { name: 'Projects could not load · Try again' });
    fireEvent.click(retry);
    expect(reloadProjects).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(projectPicker());

    fireEvent.change(projectPicker(), { target: { value: '' } });
    expect(screen.getByTestId('search').textContent).toBe('');
  });

  it('names the picked project once the projects load', () => {
    renderAt('/erp/collaboration/board?project=p1');
    expect(projectPicker().selectedOptions[0]?.textContent).toBe('Launch');
    expect(screen.queryByRole('option', { name: 'This project' })).toBeNull();
    expect(screen.queryByRole('button', { name: /Projects could not load/ })).toBeNull();
  });

  it('offers to clear the filters on the board when they hide every task', () => {
    renderAt('/erp/collaboration/board');
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a task' }), {
      target: { value: 'zebra' },
    });
    expect(screen.getByText('No matches for “zebra”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.queryByText('No matches for “zebra”')).toBeNull();
    expect(screen.getByRole('link', { name: 'Write the brief' })).toBeTruthy();
  });

  it('shows the same way out in the list view', () => {
    renderAt('/erp/collaboration/board');
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    fireEvent.click(screen.getByRole('button', { name: 'High and urgent' }));
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a task' }), {
      target: { value: 'brief' },
    });
    expect(screen.getByText('No matches for “brief”')).toBeTruthy();
    expect(screen.queryByRole('list', { name: 'Tasks: To do' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByRole('list', { name: 'Tasks: To do' })).toBeTruthy();
  });

  it('keeps the search and priority in the address, so a reload or link keeps the view', async () => {
    renderAt('/erp/collaboration/board?q=zebra&priority=high');
    expect(screen.getByRole<HTMLInputElement>('searchbox', { name: 'Find a task' }).value).toBe(
      'zebra',
    );
    expect(screen.getByText('No matches for “zebra”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByTestId('search').textContent).toBe('');

    fireEvent.change(screen.getByRole('searchbox', { name: 'Find a task' }), {
      target: { value: 'brief' },
    });
    expect(screen.getByRole<HTMLInputElement>('searchbox', { name: 'Find a task' }).value).toBe(
      'brief',
    );
    expect(screen.getByRole('link', { name: 'Write the brief' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Book the venue' })).toBeNull();
    await waitFor(() => expect(screen.getByTestId('search').textContent).toBe('?q=brief'));
  });

  it('keeps the board shown when a refresh fails, and says so quietly', () => {
    state.tasksRefreshFail = true;
    renderAt('/erp/collaboration/board');
    expect(screen.getByRole('link', { name: 'Write the brief' })).toBeTruthy();
    expect(screen.queryByText('The tasks could not load')).toBeNull();
    const notice = screen.getByText('Could not load the latest tasks. The server is away.');
    expect(notice.closest('[role="status"]')).toBeTruthy();
  });

  it('restores assignee, deadline and ordering from a shared link and clears only filters', () => {
    renderAt('/erp/collaboration/board?assignee=u1&due=overdue&sort=due');
    expect(screen.getByRole('link', { name: 'Write the brief' })).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Book the venue' })).toBeNull();
    const deadline = screen.getByRole<HTMLSelectElement>('combobox', {
      name: 'Filter by deadline',
    });
    expect(deadline.value).toBe('overdue');
    fireEvent.change(deadline, { target: { value: 'undated' } });
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByTestId('search').textContent).toBe('?sort=due');
    expect(screen.getByRole('combobox', { name: 'Filter by assignee' })).toHaveProperty(
      'value',
      '',
    );
    expect(screen.getByRole('combobox', { name: 'Sort tasks' })).toHaveProperty('value', 'due');
    expect(screen.getByRole('link', { name: 'Book the venue' })).toBeTruthy();
  });

  it('opens a new task with n and shows when the board was read', () => {
    renderAt('/erp/collaboration/board');
    const create = screen.getByRole('link', { name: 'New task' });
    expect(create.getAttribute('aria-keyshortcuts')).toBe('n');
    expect(screen.getByText(/Updated/)).toBeTruthy();
    fireEvent.keyDown(document.body, { key: 'n' });
    expect(screen.getByTestId('path').textContent).toBe('/erp/collaboration/tasks');
    expect(screen.getByTestId('search').textContent).toBe('?new=1');
  });

  it('does not carry a running timer over to the next linked task', () => {
    renderAt('/erp/collaboration/board?task=t1');
    fireEvent.click(screen.getByRole('button', { name: 'Time logs' }));
    fireEvent.click(screen.getByRole('button', { name: 'Start timer' }));
    expect(screen.getByRole('button', { name: 'Stop & fill' })).toBeTruthy();
    fireEvent.click(screen.getByText('Go to t2'));
    expect(screen.getByRole('button', { name: 'Start timer' })).toBeTruthy();
  });

  it('asks before closing a task discussion that holds an unposted comment', () => {
    renderAt('/erp/collaboration/board');
    fireEvent.click(screen.getAllByRole('button', { name: 'Comments for Write the brief' })[0]!);
    const composer = screen.getByRole('textbox', { name: 'Write a comment' });
    fireEvent.change(composer, { target: { value: 'Draft note' } });
    fireEvent.click(screen.getByRole('button', { name: 'Close panel' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard your comment?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('textbox', { name: 'Write a comment' })).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Close panel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByRole('textbox', { name: 'Write a comment' })).toBeNull();
  });
});
