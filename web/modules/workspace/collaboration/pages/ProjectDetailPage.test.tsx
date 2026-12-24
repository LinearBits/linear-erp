// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const tasks = {
  items: [
    { id: 't1', title: 'Write the brief', status: 'todo', priority: 'medium' },
    { id: 't2', title: 'Book the venue', status: 'in_progress', priority: 'high' },
  ],
  total: 2,
};

const state = { projectFails: false, tasksRefreshFail: false };
const reloadProject = vi.fn();
const createEntity = vi.fn(() => Promise.resolve({ id: 't3' }));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) =>
    key === null
      ? { data: undefined, loading: false, error: null, reload: vi.fn() }
      : key.startsWith('entity:Project:')
        ? state.projectFails
          ? { data: undefined, loading: false, error: 'The server is away.', reload: reloadProject }
          : {
              data: { id: 'p1', name: 'Launch', status: 'active', start_date: '2026-11-01' },
              loading: false,
              error: null,
              reload: reloadProject,
              updatedAt: Date.now(),
            }
        : key.startsWith('attachments:')
          ? { data: undefined, loading: false, error: null, reload: vi.fn() }
          : key.startsWith('entity:Comment:')
            ? { data: { items: [], total: 0 }, loading: false, error: null, reload: vi.fn() }
            : {
                data: tasks,
                loading: false,
                error: state.tasksRefreshFail ? 'The server is away.' : null,
                reload: vi.fn(),
                updatedAt: Date.now(),
              },
}));
vi.mock('@erp-platform/api/client', () => ({
  createEntity: (...args: unknown[]) => createEntity(...(args as [])),
  deleteEntity: vi.fn(),
  getEntity: vi.fn(),
  listEntities: vi.fn(),
  updateEntity: vi.fn(),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
  useErpBootstrap: () => ({ data: undefined }),
}));
vi.mock('@erp/hooks/useRefLabels', () => ({ useRefLabels: () => new Map<string, string>() }));
vi.mock('@erp/hooks/useErpWorkspaces', () => ({
  useErpCurrentWorkspace: () => ({ erpUserId: 'u1' }),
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

import ProjectDetailPage from './ProjectDetailPage';

afterEach(() => {
  cleanup();
  state.projectFails = false;
  state.tasksRefreshFail = false;
  reloadProject.mockClear();
  createEntity.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function renderAt(url: string) {
  render(
    <MemoryRouter initialEntries={[url]}>
      <ProjectDetailPage />
      <Search />
    </MemoryRouter>,
  );
}

describe('ProjectDetailPage', () => {
  it('shows the project with its tasks, figures and panel', () => {
    renderAt('/erp/collaboration/project?id=p1');
    expect(screen.getByRole('region', { name: 'Launch' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Write the brief' })).toBeTruthy();
    expect(screen.getByRole('complementary', { name: 'Project panel' })).toBeTruthy();
    expect(screen.getByText(/Updated/)).toBeTruthy();
  });

  it('keeps the tasks shown when their refresh fails, and says so quietly', () => {
    state.tasksRefreshFail = true;
    renderAt('/erp/collaboration/project?id=p1');
    expect(screen.getByRole('link', { name: 'Write the brief' })).toBeTruthy();
    expect(screen.queryByText('The tasks could not load')).toBeNull();
    const notice = screen.getByText('Could not load the latest tasks. The server is away.');
    expect(notice.closest('[role="status"]')).toBeTruthy();
  });

  it('asks for a project when none is picked', () => {
    renderAt('/erp/collaboration/project');
    expect(screen.getByText('No project picked')).toBeTruthy();
  });

  it('offers a retry when the project cannot load', () => {
    state.projectFails = true;
    renderAt('/erp/collaboration/project?id=p1');
    expect(screen.getByText('This project could not load')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloadProject).toHaveBeenCalledTimes(1);
  });

  it('keeps the search in the address and offers to clear it', () => {
    renderAt('/erp/collaboration/project?id=p1&q=zebra');
    expect(screen.getByText('No matches for “zebra”')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByTestId('search').textContent).toBe('?id=p1');
  });

  it('starts a new task with n and keeps focus on the title after adding it', async () => {
    renderAt('/erp/collaboration/project?id=p1');
    expect(screen.getByRole('button', { name: 'New task' }).getAttribute('aria-keyshortcuts')).toBe(
      'n',
    );
    fireEvent.keyDown(document.body, { key: 'n' });
    const title = screen.getByRole<HTMLInputElement>('textbox', { name: 'Task title' });
    expect(document.activeElement).toBe(title);

    fireEvent.change(title, { target: { value: 'Print the posters' } });
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Add' }));
      await Promise.resolve();
    });
    expect(createEntity).toHaveBeenCalledTimes(1);
    expect(title.value).toBe('');
    expect(document.activeElement).toBe(title);
  });

  it('keeps a task title typed while the previous task is being added', async () => {
    let finish: (value: unknown) => void = () => undefined;
    createEntity.mockImplementationOnce(
      () => new Promise((resolve) => (finish = resolve)) as Promise<{ id: string }>,
    );
    renderAt('/erp/collaboration/project?id=p1');
    fireEvent.keyDown(document.body, { key: 'n' });
    const title = screen.getByRole<HTMLInputElement>('textbox', { name: 'Task title' });
    fireEvent.change(title, { target: { value: 'Print the posters' } });
    fireEvent.click(screen.getByRole('button', { name: 'Add' }));
    fireEvent.change(title, { target: { value: 'Hang the posters' } });
    await act(async () => {
      finish({ id: 't3' });
      await Promise.resolve();
    });
    expect(createEntity).toHaveBeenCalledTimes(1);
    expect(title.value).toBe('Hang the posters');
  });

  it('asks before hiding the panel while the discussion holds an unposted comment', () => {
    renderAt('/erp/collaboration/project?id=p1');
    fireEvent.change(screen.getByRole('textbox', { name: 'Write a comment' }), {
      target: { value: 'Venue confirmed?' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Hide Project panel' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard your comment?' });
    fireEvent.click(within(ask).getByRole('button', { name: 'Cancel' }));
    expect(screen.getByRole('complementary', { name: 'Project panel' })).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Hide Project panel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Discard changes' }));
    expect(screen.queryByRole('complementary', { name: 'Project panel' })).toBeNull();
  });
});
