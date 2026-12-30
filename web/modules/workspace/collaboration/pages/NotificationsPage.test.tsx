// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const minutesAgo = (m: number) => new Date(Date.now() - m * 60_000).toISOString();

const unreadRows = [
  {
    id: 'n1',
    title: 'Approve the PO',
    type: 'approval',
    is_read: false,
    created_at: minutesAgo(5),
  },
  {
    id: 'n2',
    title: 'You were mentioned',
    type: 'mention',
    is_read: false,
    action_url: '/collaboration/board?task=t1&comment=c1',
    created_at: minutesAgo(9),
  },
];
const readRow = {
  id: 'n3',
  title: 'Payslip ready',
  type: 'payslip',
  is_read: true,
  created_at: minutesAgo(30),
};

const state: {
  inboxFails: boolean;
  refreshFails: boolean;
  empty: boolean;
  total: number | null;
} = {
  inboxFails: false,
  refreshFails: false,
  empty: false,
  total: null,
};
const reloadInbox = vi.fn();
const announce = vi.fn();
const updateEntity = vi.fn((..._args: unknown[]) => Promise.resolve({}));
const listEntities = vi.fn<
  () => Promise<{ items: { id: string }[]; total: number; hasMore: boolean }>
>(() => Promise.reject(new Error('The server is away.')));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string) => {
    if (key.endsWith('unread-count')) {
      return {
        data: { items: [], total: 2 },
        loading: false,
        error: null,
        reload: vi.fn(),
        updatedAt: Date.now(),
      };
    }
    if (state.inboxFails) {
      return { data: undefined, loading: false, error: 'The server is away.', reload: reloadInbox };
    }
    const items = state.empty ? [] : key.includes(':all:') ? [...unreadRows, readRow] : unreadRows;
    return {
      data: { items, total: state.total ?? items.length },
      loading: false,
      error: state.refreshFails ? 'The server is away.' : null,
      reload: reloadInbox,
      updatedAt: Date.now(),
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({
  listEntities: (...args: unknown[]) => listEntities(...(args as [])),
  updateEntity: (...args: unknown[]) => updateEntity(...args),
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  announce: (...args: unknown[]) => announce(...args),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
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

import NotificationsPage from './NotificationsPage';
import { markAllNotificationsRead } from '../lib/notifications';

afterEach(() => {
  cleanup();
  state.inboxFails = false;
  state.refreshFails = false;
  state.empty = false;
  state.total = null;
  reloadInbox.mockClear();
  announce.mockClear();
  updateEntity.mockClear();
  listEntities.mockReset();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Search() {
  return <output data-testid="search">{useLocation().search}</output>;
}

function renderAt(url: string) {
  render(
    <MemoryRouter initialEntries={[url]}>
      <NotificationsPage />
      <Search />
    </MemoryRouter>,
  );
}

describe('NotificationsPage', () => {
  it('limits bulk marking to the unread results in a filtered inbox', async () => {
    renderAt('/erp/collaboration/notifications?show=all&q=approval&priority=high');
    expect(screen.queryByRole('button', { name: 'Mark all read' })).toBeNull();
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Mark 2 on this page read' }));
    });
    expect(updateEntity.mock.calls.map((args) => args[1])).toEqual(['n1', 'n2']);
    expect(listEntities).not.toHaveBeenCalled();
  });

  it('resets pagination when the priority or order changes', () => {
    state.total = 100;
    renderAt('/erp/collaboration/notifications');
    for (const name of ['High', 'Oldest first']) {
      fireEvent.click(screen.getByRole('button', { name: 'Next page' }));
      fireEvent.click(screen.getByRole('button', { name }));
      expect(screen.getByText('1–2 of 100')).toBeTruthy();
    }
  });

  it('refuses a partial mark-all when more pages remain beyond the limit', async () => {
    let page = 0;
    listEntities.mockImplementation(async () => ({
      items: Array.from({ length: 100 }, () => ({ id: String(page++) })),
      total: 1001,
      hasMore: true,
    }));
    await expect(markAllNotificationsRead()).rejects.toThrow('mark a page at a time');
    expect(updateEntity).not.toHaveBeenCalled();
  });

  it('lists the unread notifications by day with when they arrived', () => {
    renderAt('/erp/collaboration/notifications');
    expect(screen.getAllByRole('heading', { name: /^(Today|Yesterday)/ }).length).toBeGreaterThan(
      0,
    );
    expect(screen.getByText('Approve the PO')).toBeTruthy();
    expect(screen.queryByText('Payslip ready')).toBeNull();
    expect(screen.getAllByRole('time').length).toBeGreaterThan(0);
    expect(screen.getByText(/Updated/)).toBeTruthy();
  });

  it('keeps the view and grouping in the address', () => {
    renderAt('/erp/collaboration/notifications?show=all&group=type');
    expect(screen.getByText('Payslip ready')).toBeTruthy();
    expect(screen.getByRole('heading', { name: /Payslip/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^Unread/ }));
    expect(screen.getByTestId('search').textContent).toBe('?group=type');
  });

  it('starts each view on its first page', () => {
    state.total = 100;
    renderAt('/erp/collaboration/notifications');
    fireEvent.click(screen.getByRole('button', { name: 'Next page' }));
    expect(screen.getByText('Page 2 of 3')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'All' }));
    expect(screen.getByText('Page 1 of 3')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /^Unread/ }));
    expect(screen.getByText('Page 1 of 3')).toBeTruthy();
  });

  it('moves focus to the next notification after marking one read', async () => {
    renderAt('/erp/collaboration/notifications');
    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: /^Mark read.*Approve the PO$/ }));
      await Promise.resolve();
    });
    expect(updateEntity).toHaveBeenCalledTimes(1);
    expect(announce).toHaveBeenCalledWith('Notification marked read');
    expect(document.activeElement).toBe(
      screen.getByRole('button', { name: /^Mark read.*You were mentioned$/ }),
    );
  });

  it('puts focus back on Mark all read when marking everything fails', async () => {
    renderAt('/erp/collaboration/notifications');
    const markAll = screen.getByRole('button', { name: 'Mark all read' });
    markAll.focus();
    await act(async () => {
      fireEvent.click(markAll);
      markAll.blur();
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    expect(listEntities).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Mark all read' }));
  });

  it('offers a retry when the inbox cannot load', () => {
    state.inboxFails = true;
    renderAt('/erp/collaboration/notifications');
    expect(screen.getByText('Could not load your notifications')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloadInbox).toHaveBeenCalled();
  });

  it('keeps the inbox and says so quietly when a refresh fails', () => {
    state.refreshFails = true;
    renderAt('/erp/collaboration/notifications');
    expect(screen.getByText('Approve the PO')).toBeTruthy();
    expect(screen.queryByText('Could not load your notifications')).toBeNull();
    expect(screen.queryByRole('alert')).toBeNull();
    const notice = screen
      .getAllByRole('status')
      .find((el) => el.textContent?.includes('Could not load the latest notifications.'));
    expect(notice?.textContent).toContain('The server is away.');
    expect(document.activeElement).not.toBe(notice);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloadInbox).toHaveBeenCalled();
  });

  it('raises the failure when a refresh of an empty inbox fails, since nothing is shown', () => {
    state.refreshFails = true;
    state.empty = true;
    renderAt('/erp/collaboration/notifications');
    expect(screen.getByRole('alert').textContent).toContain('Could not load your notifications');
    expect(screen.queryByText(/Could not load the latest notifications/)).toBeNull();
  });

  it('keeps Mark read focusable while it runs', async () => {
    updateEntity.mockImplementationOnce(() => new Promise(() => {}));
    renderAt('/erp/collaboration/notifications');
    const mark = screen.getByRole('button', { name: /^Mark read.*Approve the PO$/ });
    mark.focus();
    await act(async () => {
      fireEvent.click(mark);
      await Promise.resolve();
    });
    expect(mark.hasAttribute('disabled')).toBe(false);
    expect(mark.getAttribute('aria-disabled')).toBe('true');
    expect(document.activeElement).toBe(mark);
    expect(
      screen
        .getByRole('button', { name: /^Mark read.*You were mentioned$/ })
        .hasAttribute('disabled'),
    ).toBe(true);
  });

  it('keeps the pager off paper', () => {
    state.total = 100;
    renderAt('/erp/collaboration/notifications');
    const pager = screen.getByRole('navigation', { name: 'Notification pages' });
    expect(pager.getAttribute('data-print')).toBe('hide');
  });

  it('opens the page a notification links to and marks it read', async () => {
    renderAt('/erp/collaboration/notifications');
    expect(screen.queryByRole('link', { name: /^Open.*Approve the PO/ })).toBeNull();
    const open = screen.getByRole('link', { name: /^Open.*You were mentioned/ });
    expect(open.getAttribute('href')).toBe('/erp/collaboration/board?task=t1&comment=c1');
    await act(async () => {
      fireEvent.click(open);
      await Promise.resolve();
    });
    expect(updateEntity).toHaveBeenCalledWith(
      'Notification',
      'n2',
      expect.objectContaining({ is_read: true }),
    );
  });
});
