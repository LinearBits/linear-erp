// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const state = {
  tasksFail: false,
  empty: false,
  unreadFails: false,
  projectsRefreshFails: false,
  projectRefused: false,
  denied: '',
};
const keys = new Set<string>();
const reload = vi.fn();

const lists: Readonly<Record<string, { items: Record<string, unknown>[]; total: number }>> = {
  'entity:Task:collab-hub:open': {
    items: [{ id: 't1', title: 'Write the brief', status: 'todo', assigned_to_name: 'Amira' }],
    total: 1,
  },
  'entity:Task:collab-hub:done': { items: [], total: 4 },
  'entity:Project:collab-hub:live': {
    items: [{ id: 'p1', name: 'Launch', status: 'active', progress: 40, end_date: '2020-01-01' }],
    total: 1,
  },
  'entity:Notification:collab-hub:unread': { items: [], total: 3 },
  'entity:Task:collab-hub:open:urgent:1': {
    items: [{ id: 't2', title: 'Fix blocker' }],
    total: 10,
  },
  'entity:Task:collab-hub:open:urgent:2': {
    items: [{ id: 't3', title: 'Write tests' }],
    total: 10,
  },
  'entity:Project:collab-hub:live:2': { items: [{ id: 'p2', name: 'Migration' }], total: 7 },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    if (key) keys.add(key);
    if (key === 'entity:Task:collab-hub:open' && state.tasksFail) {
      return { data: undefined, loading: false, error: 'The server is away.', reload };
    }
    if (key === 'entity:Notification:collab-hub:unread' && state.unreadFails) {
      return { data: undefined, loading: false, error: 'The inbox is away.', reload };
    }
    const data = key ? lists[key] : undefined;
    const refused = key === 'entity:Project:collab-hub:live' && state.projectRefused;
    return {
      data: data && state.empty ? { items: [], total: 0 } : data,
      loading: false,
      errorStatus: refused ? 403 : null,
      error: refused
        ? 'Forbidden'
        : key === 'entity:Project:collab-hub:live' && state.projectsRefreshFails
          ? 'The server is away.'
          : null,
      reload,
      updatedAt: Date.now(),
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => permission !== state.denied,
  useErpCurrency: () => 'USD',
  useErpBootstrap: () => ({ data: undefined }),
  useErpSession: () => ({ status: 'idle', selection: { tenantId: '', companyId: '' } }),
  useErpCompanyId: () => undefined,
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

import CollaborationHubPage from './CollaborationHubPage';

afterEach(() => {
  cleanup();
  state.tasksFail = false;
  state.empty = false;
  state.unreadFails = false;
  state.projectsRefreshFails = false;
  state.projectRefused = false;
  state.denied = '';
  keys.clear();
  reload.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function renderHub() {
  render(
    <MemoryRouter initialEntries={['/erp/collaboration']}>
      <CollaborationHubPage />
    </MemoryRouter>,
  );
}

describe('CollaborationHubPage', () => {
  it('paginates tasks independently, resets the page on priority change and shows project deadlines', () => {
    renderHub();
    expect(screen.getByText(/Past end date/)).toBeTruthy();
    const picker = screen.getByRole('combobox', { name: 'Task priority' });
    fireEvent.change(picker, { target: { value: 'urgent' } });
    expect(screen.getByText('Fix blocker')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Next tasks' }));
    expect(screen.getByText('Write tests')).toBeTruthy();
    expect(screen.getByText('Launch')).toBeTruthy();
    fireEvent.change(picker, { target: { value: '' } });
    expect(screen.getByText('Write the brief')).toBeTruthy();
  });

  it('returns from a project page without changing the tasks', () => {
    render(
      <MemoryRouter initialEntries={['/erp/collaboration?projectPage=2']}>
        <CollaborationHubPage />
      </MemoryRouter>,
    );
    expect(screen.getByText('Migration')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Previous projects' }));
    expect(screen.getByText('Launch')).toBeTruthy();
    expect(screen.getByText('Write the brief')).toBeTruthy();
  });

  it('omits notification reads and shortcuts if the role lacks access', () => {
    state.denied = 'notifications:view';
    renderHub();
    expect(keys.has('entity:Notification:collab-hub:unread')).toBe(false);
    expect(screen.queryByText('Unread')).toBeNull();
    expect(screen.queryByRole('link', { name: 'Notifications' })).toBeNull();
  });

  it('drops a refused project snapshot', () => {
    state.projectRefused = true;
    renderHub();
    expect(screen.queryByText('Launch')).toBeNull();
    expect(screen.getByText('Projects could not load')).toBeTruthy();
  });

  it('reads under the keys a write to each entity re-reads', () => {
    renderHub();
    expect([...keys].sort()).toEqual([
      'entity:Notification:collab-hub:unread',
      'entity:Project:collab-hub:live',
      'entity:Task:collab-hub:done',
      'entity:Task:collab-hub:open',
    ]);
  });

  it('leaves projects out for a role that cannot see them', () => {
    state.denied = 'projects:view';
    renderHub();
    expect(keys.has('entity:Project:collab-hub:live')).toBe(false);
    expect(screen.queryByText('Launch')).toBeNull();
  });

  it('reads no tasks for a role that cannot see them, and offers no task screens', () => {
    state.denied = 'tasks:view';
    renderHub();
    expect(keys.has('entity:Task:collab-hub:open')).toBe(false);
    expect(keys.has('entity:Task:collab-hub:done')).toBe(false);
    expect(screen.queryByText('Open tasks could not load')).toBeNull();
    expect(screen.queryByRole('link', { name: 'Open work board' })).toBeNull();
    expect(screen.queryByText('Open tasks')).toBeNull();
    expect(screen.getByRole('link', { name: /Launch/ })).toBeTruthy();
  });

  it('shows open work, live projects and when they were read', () => {
    renderHub();
    expect(screen.getByRole('link', { name: /Write the brief/ })).toBeTruthy();
    expect(screen.getByRole('link', { name: /Launch/ })).toBeTruthy();
    expect(screen.getByText(/Updated/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(reload).toHaveBeenCalledTimes(4);
  });

  it('offers to create the first task and project when there are none', () => {
    state.empty = true;
    renderHub();
    expect(screen.getByText('No open tasks')).toBeTruthy();
    expect(screen.getByRole('link', { name: 'New task' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'New project' })).toBeTruthy();
  });

  it('keeps the rest of the hub when the open tasks fail, with a retry', () => {
    state.tasksFail = true;
    renderHub();
    expect(screen.getByText('Open tasks could not load')).toBeTruthy();
    expect(screen.getByRole('link', { name: /Launch/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledTimes(1);
    expect(screen.queryByText(/Could not load the latest figures/)).toBeNull();
  });

  it('says quietly when a figure without its own section could not load', () => {
    state.unreadFails = true;
    renderHub();
    const notice = screen.getByText('Could not load the latest figures. The inbox is away.');
    expect(notice.closest('[role="status"]')).toBeTruthy();
    expect(screen.queryByRole('alert')).toBeNull();
    expect(screen.queryByText(/Updated/)).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('says nothing about a figure that is hidden with the summary tiles', () => {
    state.unreadFails = true;
    updateErpPrefs((prefs) => ({ ...prefs, showKpis: false }));
    renderHub();
    expect(screen.queryByText(/Could not load the latest figures/)).toBeNull();
  });

  it('keeps the projects shown when their refresh fails, and says so quietly', () => {
    state.projectsRefreshFails = true;
    renderHub();
    expect(screen.getByRole('link', { name: /Launch/ })).toBeTruthy();
    expect(screen.queryByText('Projects could not load')).toBeNull();
    expect(screen.getByText(/Could not load the latest figures/)).toBeTruthy();
  });
});
