/**
 * @vitest-environment happy-dom
 */
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { AdvisorFinding } from '../lib/advisors';

const READ_AT = Date.now() - 2 * 60_000;

function finding(
  id: string,
  severity: AdvisorFinding['severity'],
  title: string,
  to: string,
): AdvisorFinding {
  return {
    id,
    severity,
    area: 'Sales',
    title,
    description: `${title}, described.`,
    count: 2,
    countLabel: '2',
    link: { label: 'Open', to },
    samples: [],
  };
}

const FINDINGS = [
  finding('overdue', 'warning', 'Invoices past due', '/erp/sales/invoices'),
  {
    ...finding('approvals', 'info', 'Approvals waiting', '/erp/operations/approvals'),
    area: 'Operations' as const,
    samples: [{ id: '1', label: 'Café North', detail: 'Pending', to: '/erp/operations/approvals' }],
  },
];

const run = vi.hoisted(() => ({ failed: false }));
vi.mock('../hooks/useAdvisors', () => ({
  useAdvisors: () => ({
    data: run.failed
      ? { findings: [], ran: 2, failed: [{ title: 'Stock', message: 'Unavailable' }] }
      : { findings: FINDINGS, ran: 3, failed: [] },
    loading: false,
    error: null,
    errorStatus: null,
    updatedAt: READ_AT,
    reload: vi.fn(),
    checks: [{ id: 'a' }, { id: 'b' }, { id: 'c' }],
    pending: false,
  }),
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

import AdvisorsPage from './AdvisorsPage';

afterEach(() => {
  run.failed = false;
  cleanup();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Location() {
  const { pathname, search } = useLocation();
  return <output aria-label="Location">{`${pathname}${search}`}</output>;
}

function renderPage(search = '') {
  return render(
    <MemoryRouter initialEntries={[`/erp/dashboard/advisors${search}`]}>
      <AdvisorsPage />
      <Location />
    </MemoryRouter>,
  );
}

const location = () => screen.getByLabelText('Location').textContent;

describe('AdvisorsPage', () => {
  it('narrows findings by area and example and clears both filters together', () => {
    renderPage();
    fireEvent.change(screen.getByRole('combobox', { name: 'Business area' }), {
      target: { value: 'Operations' },
    });
    expect(location()).toBe('/erp/dashboard/advisors?area=Operations');
    expect(screen.queryByText('Invoices past due')).toBeNull();
    const search = screen.getByRole('searchbox', { name: 'Search findings' });
    fireEvent.change(search, { target: { value: 'north cafe' } });
    expect(screen.getByText('Approvals waiting')).toBeTruthy();
    fireEvent.change(search, { target: { value: 'miss' } });
    expect(screen.getByText('No matching findings')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all' }));
    expect(location()).toBe('/erp/dashboard/advisors');
    expect(screen.getByText('Invoices past due')).toBeTruthy();
  });

  it('reports an incomplete run when the successful checks returned no findings', () => {
    run.failed = true;
    renderPage();
    expect(screen.getByText('Checks incomplete')).toBeTruthy();
    expect(screen.queryByText('All clear')).toBeNull();
  });

  it('lists every finding with when the checks ran', () => {
    renderPage();
    const page = screen.getByRole('region', { name: 'Advisors' });
    expect(within(page).getByText(/^Updated/)).toBeTruthy();
    expect(screen.getByRole('article', { name: 'Warning: Invoices past due' })).toBeTruthy();
    expect(screen.getByRole('article', { name: 'Suggestion: Approvals waiting' })).toBeTruthy();
  });

  it('keeps the severity in the address', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: /^Warnings/ }));
    expect(location()).toBe('/erp/dashboard/advisors?severity=warning');
    expect(screen.queryByRole('article', { name: /Approvals waiting/ })).toBeNull();
  });

  it('offers a way back when a severity has no findings', () => {
    renderPage('?severity=critical');
    expect(screen.getByText('No critical findings')).toBeTruthy();
    expect(screen.getByText('Pick another severity to see the rest.')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show all' }));
    expect(location()).toBe('/erp/dashboard/advisors');
    expect(screen.getByRole('article', { name: /Approvals waiting/ })).toBeTruthy();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: /^All/ }));
  });

  it('prints the chosen severity as the report’s parameter', () => {
    renderPage('?severity=warning');
    const toolbar = screen.getByRole('group', { name: 'Findings controls' });
    expect(toolbar.getAttribute('data-print')).toBe('params');
  });

  it('moves a cursor with j and k and opens the finding with Enter', () => {
    renderPage();
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'k' });
    const card = screen.getByRole('article', { name: 'Warning: Invoices past due' });
    expect(card.getAttribute('data-active')).toBe('true');
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(location()).toBe('/erp/sales/invoices');
  });

  it('marks the cursor’s row in the list view', () => {
    renderPage();
    fireEvent.click(screen.getByRole('button', { name: 'List' }));
    fireEvent.keyDown(document.body, { key: 'j' });
    const list = screen.getByRole('list', { name: 'Findings' });
    const rows = within(list).getAllByRole('listitem');
    expect(rows[0]?.getAttribute('data-active')).toBe('true');
    expect(rows[0]?.className).toContain('erp-cursor-row');
    expect(rows[1]?.getAttribute('data-active')).toBeNull();
  });
});
