// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const FINISHED = 'entity:ImportHistory:monitor:finished';
const ACTIVE = 'entity:ImportHistory:monitor:active';
const lastErrors = new Map<string, string>();
const reloads = new Map<string, ReturnType<typeof vi.fn>>();
let reloading = false;
const finishedRow = (id: string, failed: number, day: string) => ({
  id,
  file_name: `${id}.csv`,
  entity_label: 'Customers',
  status: failed > 0 ? 'partial' : 'completed',
  successful_records: 10,
  failed_records: failed,
  import_date: `${day}T09:00:00Z`,
  ...(id === 'imp-a' ? { entity: 'Customer', undo_until: '2099-01-20T09:00:00Z' } : {}),
});
const ROWS = [
  finishedRow('imp-a', 0, '2026-12-01'),
  finishedRow('imp-b', 4, '2026-11-30'),
  finishedRow('imp-c', 1, '2026-11-29'),
];

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    let reload = key ? reloads.get(key) : undefined;
    if (key && !reload) {
      reload = vi.fn();
      reloads.set(key, reload);
    }
    const lastError = key ? (lastErrors.get(key) ?? null) : null;
    return {
      data: key
        ? key === FINISHED
          ? { items: ROWS, total: 40, truncated: false }
          : { items: [], total: 0, truncated: false }
        : undefined,
      error: reloading ? null : lastError,
      errorStatus: null,
      loading: reloading,
      updatedAt: key ? Date.now() - 60_000 : null,
      lastError,
      reload: reload ?? vi.fn(),
    };
  },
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

import ImportMonitorPage from './ImportMonitorPage';

function Where() {
  const location = useLocation();
  return <output data-testid="where">{`${location.pathname}${location.search}`}</output>;
}

afterEach(() => {
  cleanup();
  lastErrors.clear();
  reloads.clear();
  reloading = false;
});

const monitor = (path: string) => (
  <MemoryRouter initialEntries={[path]}>
    <Routes>
      <Route
        path="*"
        element={
          <>
            <ImportMonitorPage />
            <Where />
          </>
        }
      />
    </Routes>
  </MemoryRouter>
);

function renderMonitor(path = '/erp/operations/import-monitor') {
  return render(monitor(path));
}

const table = () => screen.getByRole('table', { name: 'Latest finished imports' });
const fileOrder = () =>
  within(table())
    .getAllByRole('row')
    .slice(1)
    .map((row) => row.querySelector('td span span')?.textContent);
const where = () => screen.getByTestId('where').textContent;

describe('ImportMonitorPage', () => {
  it('combines file and outcome filters and clears them when nothing matches', () => {
    renderMonitor('/erp/operations/import-monitor?q=imp-a&outcome=undoable');
    expect(fileOrder()).toEqual(['imp-a.csv']);
    fireEvent.change(screen.getByLabelText('Import outcome'), { target: { value: 'partial' } });
    expect(screen.getByText('No matching imports')).toBeTruthy();
    expect(screen.getByRole('button', { name: /Download imports/ })).toHaveProperty(
      'disabled',
      true,
    );
    fireEvent.click(screen.getByText('Show every import'));
    expect(fileOrder()).toEqual(['imp-a.csv', 'imp-b.csv', 'imp-c.csv']);
  });

  it('lists the finished imports with when each ran and when the page was read', () => {
    renderMonitor();
    expect(fileOrder()).toEqual(['imp-a.csv', 'imp-b.csv', 'imp-c.csv']);
    expect(table().querySelector('time')?.getAttribute('dateTime')).toBe(
      '2026-12-01T09:00:00.000Z',
    );
    expect(screen.getByText(/^Showing 3 of 40 imports that finished/)).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('keeps a failed poll on screen as a quiet line while the next read runs', () => {
    lastErrors.set(ACTIVE, 'Offline');
    const { rerender } = renderMonitor();
    expect(screen.queryByRole('alert')).toBeNull();
    const running = screen.getByRole('region', { name: /Running/ });
    const line = within(running)
      .getByText('Could not load the latest progress. Offline')
      .closest<HTMLElement>('[role="status"]');
    if (!line) throw new Error('no quiet failure line');
    expect(line.getAttribute('aria-live')).toBe('off');
    expect(fileOrder()).toEqual(['imp-a.csv', 'imp-b.csv', 'imp-c.csv']);

    reloading = true;
    rerender(monitor('/erp/operations/import-monitor'));
    expect(line.isConnected).toBe(true);

    reloading = false;
    rerender(monitor('/erp/operations/import-monitor'));
    fireEvent.click(within(line).getByRole('button', { name: 'Try again' }));
    expect(reloads.get(ACTIVE)).toHaveBeenCalledTimes(1);
    expect(reloads.get(FINISHED)).not.toHaveBeenCalled();

    lastErrors.delete(ACTIVE);
    rerender(monitor('/erp/operations/import-monitor'));
    expect(line.isConnected).toBe(false);
  });

  it('moves focus to the section heading once a retried poll succeeds', () => {
    lastErrors.set(ACTIVE, 'Offline');
    const { rerender } = renderMonitor();
    const running = screen.getByRole('region', { name: /Running/ });
    const line = within(running)
      .getByText('Could not load the latest progress. Offline')
      .closest<HTMLElement>('[role="status"]');
    if (!line) throw new Error('no quiet failure line');
    within(line).getByRole('button', { name: 'Try again' }).focus();

    lastErrors.delete(ACTIVE);
    rerender(monitor('/erp/operations/import-monitor'));
    expect(line.isConnected).toBe(false);
    expect(document.activeElement).toBe(within(running).getByRole('button', { name: /^Running/ }));
  });

  it('says when the finished imports could not be read again, over the ones shown', () => {
    lastErrors.set(FINISHED, 'Timed out');
    renderMonitor();
    const finished = screen.getByRole('region', { name: /Latest finished/ });
    expect(finished.textContent).toContain('Could not load the latest finished imports. Timed out');
    expect(screen.queryByRole('alert')).toBeNull();
    expect(fileOrder()).toEqual(['imp-a.csv', 'imp-b.csv', 'imp-c.csv']);
  });

  it('says until when an import can be undone', () => {
    renderMonitor();
    const rows = within(table()).getAllByRole('row').slice(1);
    expect(rows[0]?.textContent).toContain('2099');
    expect(rows[1]?.textContent).not.toContain('2099');
  });

  it('sorts by the rows left out', () => {
    renderMonitor();
    const header = within(table()).getByRole('button', { name: /Left out/ });
    fireEvent.click(header);
    expect(fileOrder()).toEqual(['imp-a.csv', 'imp-c.csv', 'imp-b.csv']);
    fireEvent.click(within(table()).getByRole('button', { name: /Left out/ }));
    expect(fileOrder()).toEqual(['imp-b.csv', 'imp-c.csv', 'imp-a.csv']);
    expect(
      within(table())
        .getAllByRole('columnheader')
        .find((th) => th.getAttribute('aria-sort'))
        ?.getAttribute('aria-sort'),
    ).toBe('descending');
  });

  it('keeps the sort in the address, so a reload or a link keeps it', () => {
    renderMonitor('/erp/operations/import-monitor?sort=out');
    expect(fileOrder()).toEqual(['imp-a.csv', 'imp-c.csv', 'imp-b.csv']);

    fireEvent.click(within(table()).getByRole('button', { name: /Left out/ }));
    expect(where()).toBe('/erp/operations/import-monitor?sort=-out');
    expect(fileOrder()).toEqual(['imp-b.csv', 'imp-c.csv', 'imp-a.csv']);

    fireEvent.click(within(table()).getByRole('button', { name: /When/ }));
    fireEvent.click(within(table()).getByRole('button', { name: /When/ }));
    expect(where()).toBe('/erp/operations/import-monitor');
    expect(fileOrder()).toEqual(['imp-a.csv', 'imp-b.csv', 'imp-c.csv']);
  });

  it('reads an unknown sort as the newest first', () => {
    renderMonitor('/erp/operations/import-monitor?sort=file');
    expect(fileOrder()).toEqual(['imp-a.csv', 'imp-b.csv', 'imp-c.csv']);
  });

  it('opens a finished import from its row or with j and Enter, and n starts a new one', () => {
    renderMonitor();
    fireEvent.click(within(table()).getByText('imp-b.csv'));
    expect(where()).toBe('/erp/operations/import-monitor?import=imp-b');
    expect(screen.getByRole('dialog')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    expect(where()).toBe('/erp/operations/import-monitor');

    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(where()).toBe('/erp/operations/import-monitor?import=imp-a');
    fireEvent.click(screen.getByRole('button', { name: 'Close' }));

    expect(
      screen.getByRole('link', { name: 'Import data' }).getAttribute('aria-keyshortcuts'),
    ).toBe('n');
    fireEvent.keyDown(document.body, { key: 'n' });
    expect(where()).toBe('/erp/operations/import-wizard');
  });
});
