// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const entry = {
  id: 'e1',
  user_id: 'u1',
  entity_id: 'inv7',
  action: 'update',
  entity_type: 'Invoice',
  entity_name: 'INV-7',
  user_name: 'Ada Lovelace',
  created_at: '2026-11-30T10:00:00Z',
  status: 'success',
  changes: { before: { total: 10 }, after: { total: 12 } },
};

const state = vi.hoisted(() => ({
  failing: null as string | null,
  pending: null as RegExp | null,
  items: null as readonly unknown[] | null,
  total: null as number | null,
}));

const failed = () => ({
  data: undefined,
  loading: false,
  error: 'The server is unavailable',
  errorStatus: 503,
  reload: vi.fn(),
});

const pending = () => ({
  data: undefined,
  loading: true,
  error: null,
  errorStatus: null,
  reload: vi.fn(),
});

const loaded = (data: unknown) => ({
  data,
  loading: false,
  error: null,
  errorStatus: null,
  reload: vi.fn(),
});

vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => {
    if (state.failing && key?.startsWith(state.failing)) return failed();
    if (key && state.pending?.test(key)) return pending();
    if (key?.startsWith('reports:audit:list') && key.endsWith(':nobody'))
      return loaded({ items: [], total: 0 });
    if (key?.startsWith('reports:audit:list:failed:')) return loaded({ items: [], total: 0 });
    if (key?.startsWith('reports:audit:list'))
      return loaded({ items: state.items ?? [entry], total: state.total ?? 1 });
    if (key?.startsWith('reports:audit:counts'))
      return loaded({ all: 1, update: 1, failed: 0, serious: 0 });
    if (key?.endsWith(':legacy') && key.startsWith('reports:audit:entry'))
      return loaded({ ...entry, user_id: null, user_email: 'ada@example.test' });
    if (key?.startsWith('reports:audit:entry')) return loaded(entry);
    return loaded(undefined);
  },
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
vi.mock('@erp/components/Sheet', () => ({
  Sheet: ({
    open,
    title,
    children,
  }: {
    readonly open: boolean;
    readonly title: string;
    readonly children: ReactNode;
  }) =>
    open ? (
      <div role="dialog" aria-label={title}>
        {children}
      </div>
    ) : null,
}));

import AuditLogPage from './AuditLogPage';

const originalMatchMedia = window.matchMedia;

afterEach(() => {
  cleanup();
  window.matchMedia = originalMatchMedia;
  state.failing = null;
  state.pending = null;
  state.items = null;
  state.total = null;
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function setWide(wide: boolean) {
  window.matchMedia = vi.fn(
    () =>
      ({
        matches: wide,
        addEventListener: () => undefined,
        removeEventListener: () => undefined,
      }) as unknown as MediaQueryList,
  );
}

function Search() {
  const location = useLocation();
  return (
    <>
      <output aria-label="Path">{location.pathname}</output>
      <output aria-label="Query">{location.search}</output>
    </>
  );
}

function Back() {
  const navigate = useNavigate();
  return (
    <button tabIndex={0} type="button" onClick={() => void navigate(-1)}>
      Go back
    </button>
  );
}

const spoken = () => document.querySelector('[data-announcer="polite"]')?.textContent ?? '';

function Navigate() {
  const navigate = useNavigate();
  return (
    <button tabIndex={0} type="button" onClick={() => void navigate('/erp/reports/audit-log')}>
      Clear the address search
    </button>
  );
}

function renderAt(search: string) {
  return render(
    <MemoryRouter initialEntries={[`/erp/reports/audit-log${search}`]}>
      <AuditLogPage />
      <Search />
    </MemoryRouter>,
  );
}

describe('AuditLogPage', () => {
  it('follows a user, type or specific record from an entry and clears unrelated filters', () => {
    setWide(true);
    state.total = 100;
    renderAt('?period=30d&record=e1&page=2&q=old&view=update');
    const query = () => screen.getByLabelText('Query').textContent;
    const follow = (name: string) => fireEvent.click(screen.getByRole('button', { name }));
    follow('Same record');
    expect(query()).toBe('?period=30d&entity=Invoice&item=inv7');
    follow('Show all invoice activity');
    expect(query()).toBe('?period=30d&entity=Invoice');
    follow('Remove record type filter');
    expect(query()).toBe('?period=30d');
    fireEvent.click(screen.getByText('INV-7'));
    follow('Same user');
    expect(query()).toBe('?period=30d&user=u1');
    fireEvent.click(screen.getByText('INV-7'));
    follow('Same record type');
    expect(query()).toBe('?period=30d&entity=Invoice');
  });

  it('offers a search for older entries that only carry an email', () => {
    setWide(true);
    renderAt('?record=legacy');
    fireEvent.click(screen.getByRole('button', { name: 'Search by email' }));
    expect(screen.getByLabelText('Query').textContent).toBe('?q=ada%40example.test');
  });

  it('recovers the last available page when a link points past the end', () => {
    state.total = 51;
    renderAt('?page=9');
    expect(screen.getByLabelText('Query').textContent).toBe('?page=2');
  });

  it('opens ?record= beside the log on wide screens, and hiding it closes the entry', () => {
    setWide(true);
    renderAt('?record=e1');
    expect(screen.getByRole('region', { name: /^Entries/ })).toBeTruthy();
    const inspector = screen.getByRole('complementary', { name: 'Audit entry' });
    expect(within(inspector).getByText('INV-7', { exact: false })).toBeTruthy();
    expect(screen.queryByRole('dialog')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'Hide Audit entry' }));
    expect(screen.getByLabelText('Query').textContent).not.toContain('record=');
    expect(screen.queryByRole('complementary', { name: 'Audit entry' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Show Audit entry' })).toBeTruthy();
  });

  it('prompts for an entry while the wide inspector has none open', () => {
    setWide(true);
    renderAt('');
    const inspector = screen.getByRole('complementary', { name: 'Audit entry' });
    expect(within(inspector).getByText('No entry open')).toBeTruthy();
  });

  it('opens ?record= in a sheet on narrow screens', () => {
    setWide(false);
    renderAt('?record=e1');
    expect(screen.queryByRole('complementary')).toBeNull();
    expect(screen.getByRole('dialog', { name: 'Changed invoice' })).toBeTruthy();
  });

  it('keeps the filters bar sticky from the lg breakpoint only, and prints its choices', () => {
    setWide(false);
    renderAt('');
    const bar = screen.getByRole('group', { name: 'Audit filters' });
    expect(bar.classList.contains('erp-toolbar--sticky-lg')).toBe(true);
    expect(bar.classList.contains('erp-toolbar--sticky')).toBe(false);
    expect(bar.getAttribute('data-print')).toBe('params');
  });

  it('raises one alert when the log and its totals both fail', () => {
    setWide(false);
    state.failing = 'reports:audit:';
    renderAt('');
    const alerts = screen.getAllByRole('alert');
    expect(alerts).toHaveLength(1);
    expect(alerts[0]?.textContent).toContain('The audit log could not load');
    expect(screen.queryByText(/Could not load the audit totals/)).toBeNull();
  });

  it('shows a failed totals strip as a quiet compact row that leaves focus where it was', () => {
    setWide(false);
    state.failing = 'reports:audit:counts';
    renderAt('');
    expect(screen.queryByRole('alert')).toBeNull();
    const row = screen.getByText(/^Could not load the audit totals\./).closest('[role="status"]');
    expect(row).toBeTruthy();
    expect(within(row as HTMLElement).getByRole('button', { name: 'Try again' })).toBeTruthy();
    expect(document.activeElement).toBe(document.body);
    expect(screen.getByRole('region', { name: /^Entries/ })).toBeTruthy();
  });

  it('shows the search from the address after it changes outside the field', () => {
    setWide(false);
    render(
      <MemoryRouter initialEntries={['/erp/reports/audit-log?q=Ada']}>
        <AuditLogPage />
        <Navigate />
      </MemoryRouter>,
    );
    const field = screen.getByRole('searchbox', { name: 'Search the audit log' });
    expect((field as HTMLInputElement).value).toBe('Ada');
    fireEvent.click(screen.getByRole('button', { name: 'Clear the address search' }));
    expect((field as HTMLInputElement).value).toBe('');
  });

  it('tells a search that found nothing from an empty period, and clears it into the search box', () => {
    setWide(false);
    renderAt('?view=update&q=nobody');
    const entries = screen.getByRole('region', { name: /^Entries/ });
    expect(within(entries).getByText('No matches for “nobody”')).toBeTruthy();
    expect(within(entries).queryByText('Nothing recorded in this period')).toBeNull();
    fireEvent.click(within(entries).getByRole('button', { name: 'Clear filters' }));
    const query = screen.getByLabelText('Query').textContent ?? '';
    expect(query).not.toContain('q=');
    expect(query).not.toContain('view=');
    expect(document.activeElement).toBe(
      screen.getByRole('searchbox', { name: 'Search the audit log' }),
    );
  });

  it('says no entries match a view that holds none, and clears it into the search box', () => {
    setWide(false);
    renderAt('?view=failed');
    const entries = screen.getByRole('region', { name: /^Entries/ });
    expect(within(entries).getByText('No entries match')).toBeTruthy();
    expect(within(entries).getByText('Clear the filters or pick another view.')).toBeTruthy();
    fireEvent.click(within(entries).getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByLabelText('Query').textContent).not.toContain('view=');
    expect(document.activeElement).toBe(
      screen.getByRole('searchbox', { name: 'Search the audit log' }),
    );
  });

  it('opens the entry under the j/k cursor with Enter', () => {
    setWide(false);
    renderAt('');
    fireEvent.keyDown(document.body, { key: 'j' });
    expect(
      screen.getByRole('table', { name: 'Audit entries' }).querySelector('[data-active="true"]'),
    ).toBeTruthy();
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(screen.getByLabelText('Query').textContent).toContain('record=e1');
    expect(screen.getByRole('dialog', { name: 'Changed invoice' })).toBeTruthy();
  });

  it('moves the j/k cursor over an entry that has no id', () => {
    setWide(false);
    state.items = [{ ...entry, id: undefined }];
    renderAt('');
    fireEvent.keyDown(document.body, { key: 'j' });
    const active = screen
      .getByRole('table', { name: 'Audit entries' })
      .querySelector('[data-active="true"]');
    expect(active?.textContent).toContain('INV-7');
  });

  it('keeps the pager, and focus on it, while the next page loads', () => {
    setWide(false);
    state.total = 120;
    state.pending = /^reports:audit:list:all:[^:]+:2:/;
    renderAt('');
    const older = within(screen.getByRole('navigation', { name: 'Pages' })).getByRole('button', {
      name: 'Older',
    });
    older.focus();
    fireEvent.click(older);
    expect(screen.getByLabelText('Query').textContent).toContain('page=2');
    const pages = screen.getByRole('navigation', { name: 'Pages' });
    expect(within(pages).getByText('51–100 of 120')).toBeTruthy();
    expect(document.activeElement).toBe(older);
    const csv = screen.getByRole('button', { name: 'Download the audit log as CSV' });
    expect((csv as HTMLButtonElement).disabled).toBe(false);
  });

  it('moves focus to Newer once Older reaches the oldest page', async () => {
    setWide(false);
    state.total = 120;
    renderAt('?page=2');
    const pages = screen.getByRole('navigation', { name: 'Pages' });
    const older = within(pages).getByRole('button', { name: 'Older' });
    older.focus();
    fireEvent.click(older);
    expect(screen.getByLabelText('Query').textContent).toContain('page=3');
    expect((older as HTMLButtonElement).disabled).toBe(true);
    await waitFor(() =>
      expect(document.activeElement).toBe(within(pages).getByRole('button', { name: 'Newer' })),
    );
  });

  it('moves focus to Older once Newer reaches the newest page', async () => {
    setWide(false);
    state.total = 120;
    renderAt('?page=2');
    const pages = screen.getByRole('navigation', { name: 'Pages' });
    const newer = within(pages).getByRole('button', { name: 'Newer' });
    newer.focus();
    fireEvent.click(newer);
    expect(screen.getByLabelText('Query').textContent).not.toContain('page=');
    expect((newer as HTMLButtonElement).disabled).toBe(true);
    await waitFor(() =>
      expect(document.activeElement).toBe(within(pages).getByRole('button', { name: 'Older' })),
    );
  });

  it('leaves no dead history step behind an entry opened and closed again', () => {
    setWide(true);
    render(
      <MemoryRouter initialEntries={['/erp/reports', '/erp/reports/audit-log']} initialIndex={1}>
        <AuditLogPage />
        <Search />
        <Back />
      </MemoryRouter>,
    );
    fireEvent.click(
      screen.getByRole('table', { name: 'Audit entries' }).querySelector('tbody tr td')!,
    );
    expect(screen.getByLabelText('Query').textContent).toContain('record=e1');
    fireEvent.click(screen.getByRole('button', { name: 'Hide Audit entry' }));
    fireEvent.click(screen.getByRole('button', { name: 'Go back' }));
    expect(screen.getByLabelText('Path').textContent).toBe('/erp/reports');
  });

  it('says how many entries a new view holds', async () => {
    setWide(false);
    renderAt('');
    fireEvent.click(screen.getByRole('button', { name: /^Changed/ }));
    expect(screen.getByLabelText('Query').textContent).toContain('view=update');
    await waitFor(() => expect(spoken()).toBe('1 entry'));
  });
});
