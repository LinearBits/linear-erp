// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const PENDING = 'operations:hub:pending';
const IMPORTS = 'operations:hub:imports';
const reloads = new Map<string, ReturnType<typeof vi.fn>>();
const failing = new Set<string>();
const lastErrors = new Map<string, string>();
const DATA: Record<string, { items: Record<string, unknown>[]; total: number }> = {
  [PENDING]: {
    items: [
      {
        id: 'apr-1',
        entity_type: 'leave_request',
        entity_id: 'lv-1',
        status: 'pending',
        created_at: '2026-12-01T09:00:00Z',
      },
    ],
    total: 3,
  },
  [IMPORTS]: {
    items: [
      {
        id: 'imp-1',
        file_name: 'customers.csv',
        entity_label: 'Customers',
        status: 'completed',
        successful_records: 12,
        import_date: '2026-12-01T08:00:00Z',
      },
      {
        id: 'imp-2',
        file_name: 'suppliers.csv',
        entity_label: 'Suppliers',
        status: 'completed',
        successful_records: 3,
        import_date: 'soon',
      },
    ],
    total: 6,
  },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const failed = key !== null && failing.has(key);
    let reload = key ? reloads.get(key) : undefined;
    if (key && !reload) {
      reload = vi.fn();
      reloads.set(key, reload);
    }
    return {
      data: key && !failed ? DATA[key] : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      updatedAt: key && !failed ? Date.now() - 60_000 : null,
      lastError: key ? (lastErrors.get(key) ?? (failed ? 'Offline' : null)) : null,
      reload: reload ?? vi.fn(),
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'USD',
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

import OperationsHubPage from './OperationsHubPage';

afterEach(() => {
  cleanup();
  reloads.clear();
  failing.clear();
  lastErrors.clear();
});

const hub = () => (
  <MemoryRouter initialEntries={['/erp/operations']}>
    <OperationsHubPage />
  </MemoryRouter>
);

function renderHub() {
  return render(hub());
}

describe('OperationsHubPage', () => {
  it('shows what waits, the latest imports with when they ran, and when it was read', () => {
    renderHub();
    expect(screen.getByRole('region', { name: /Waiting for a decision/ })).toBeTruthy();
    const imports = screen.getByRole('list', { name: 'Imported files' });
    expect(within(imports).getByText('customers.csv')).toBeTruthy();
    const when = imports.querySelector('time');
    expect(when?.getAttribute('dateTime')).toBe('2026-12-01T08:00:00.000Z');
    expect(screen.getByText(/^Updated/)).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Refresh' }));
    expect(reloads.get(PENDING)).toHaveBeenCalledTimes(1);
    expect(reloads.get(IMPORTS)).toHaveBeenCalledTimes(1);
  });

  it('prints no separator before an import time that cannot be read', () => {
    renderHub();
    const imports = screen.getByRole('list', { name: 'Imported files' });
    const line = (file: string) =>
      within(imports).getByText(file).closest('li')?.querySelector('span span:last-child');
    expect(line('customers.csv')?.textContent).toMatch(/^Customers · 12 rows in · \S/);
    expect(line('suppliers.csv')?.textContent).toBe('Suppliers · 3 rows in');
  });

  it('says quietly when a refresh failed over the imports still shown', () => {
    lastErrors.set(IMPORTS, 'Offline');
    renderHub();
    expect(screen.queryByRole('alert')).toBeNull();
    const panel = screen.getByRole('region', { name: /Latest imports/ });
    const line = within(panel)
      .getByText('Could not load the imports. Offline')
      .closest<HTMLElement>('[role="status"]');
    if (!line) throw new Error('no quiet failure line');
    expect(within(panel).getByText('customers.csv')).toBeTruthy();
    fireEvent.click(within(line).getByRole('button', { name: 'Try again' }));
    expect(reloads.get(IMPORTS)).toHaveBeenCalledTimes(1);
    expect(reloads.get(PENDING)).not.toHaveBeenCalled();
  });

  it('moves focus to the panel heading once a retried refresh succeeds', () => {
    lastErrors.set(IMPORTS, 'Offline');
    const { rerender } = renderHub();
    const panel = screen.getByRole('region', { name: /Latest imports/ });
    const line = within(panel)
      .getByText('Could not load the imports. Offline')
      .closest<HTMLElement>('[role="status"]');
    if (!line) throw new Error('no quiet failure line');
    within(line).getByRole('button', { name: 'Try again' }).focus();

    lastErrors.delete(IMPORTS);
    rerender(hub());
    expect(line.isConnected).toBe(false);
    expect(document.activeElement).toBe(
      within(panel).getByRole('button', { name: /^Latest imports/ }),
    );
  });

  it('keeps the page working when one panel fails to load', () => {
    failing.add(IMPORTS);
    renderHub();
    expect(screen.getByRole('alert').textContent).toContain('The imports could not load');
    expect(screen.getByRole('list', { name: 'Newest requests' })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads.get(IMPORTS)).toHaveBeenCalledTimes(1);
  });
});
