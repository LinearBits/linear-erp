// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { usePageShortcuts } from '@erp/components/pageKeys';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const PLANS = 'entity:BenefitPlan:benefits-hub';
const ENROLLMENTS = 'entity:BenefitEnrollment:benefits-hub-active';
const saved = vi.hoisted(() => vi.fn<(file: Blob, name: string) => void>());
vi.mock('@erp-platform/api/attachments', () => ({ saveBlob: saved }));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () =>
    new Map([
      ['e1', 'Ada Lovelace'],
      ['e2', 'Omar'],
      ['e3', 'Lee'],
    ]),
  readLabelsOnly: (labels: ReadonlyMap<string, string>) => labels,
}));
const failing = new Set<string>();
const stale = new Set<string>();
const denied = new Set<string>();
const answers: Record<string, unknown> = {};
const readAt: { value: number | null } = { value: null };
const reloads: Record<string, ReturnType<typeof vi.fn>> = {
  [PLANS]: vi.fn(),
  [ENROLLMENTS]: vi.fn(),
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const failed = key !== null && failing.has(key);
    return {
      data:
        key && !failed ? (answers[key] ?? { items: [], total: 0, truncated: false }) : undefined,
      error: failed || (key !== null && stale.has(key)) ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      updatedAt: readAt.value,
      reload: (key && reloads[key]) ?? vi.fn(),
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => (permission: string) => !denied.has(permission),
  useErpCurrency: () => 'USD',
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

import BenefitsHubPage from './BenefitsHubPage';

afterEach(() => {
  saved.mockReset();
  cleanup();
  failing.clear();
  stale.clear();
  denied.clear();
  for (const key of Object.keys(answers)) delete answers[key];
  readAt.value = null;
  for (const reload of Object.values(reloads)) reload.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Where() {
  const location = useLocation();
  return <output aria-label="Location">{`${location.pathname}${location.search}`}</output>;
}

function Shortcuts() {
  const keys = usePageShortcuts();
  return (
    <ul aria-label="On this page">
      {keys.map(({ key, label }) => (
        <li key={`${key} ${label}`}>{`${key} ${label}`}</li>
      ))}
    </ul>
  );
}

function renderHub() {
  render(
    <MemoryRouter initialEntries={['/erp/benefits']}>
      <BenefitsHubPage />
      <Where />
      <Shortcuts />
    </MemoryRouter>,
  );
}

const listedKeys = () =>
  within(screen.getByRole('list', { name: 'On this page' }))
    .queryAllByRole('listitem')
    .map((item) => item.textContent);

function plan(id: string, name: string, employee: number, employer: number) {
  return {
    id,
    plan_code: id.toUpperCase(),
    name,
    plan_type: 'medical',
    employee_cost: employee,
    employer_cost: employer,
    status: 'active',
  };
}

function loadPlans() {
  answers[PLANS] = {
    items: [plan('p1', 'Medical', 50, 150), plan('p2', 'Dental', 10, 10), plan('p3', 'Gym', 5, 5)],
    total: 3,
    truncated: false,
  };
  answers[ENROLLMENTS] = {
    items: [
      { id: 'n1', employee_id: 'e1', benefit_plan_id: 'p1', status: 'active' },
      { id: 'n2', employee_id: 'e2', benefit_plan_id: 'p2', status: 'active' },
      { id: 'n3', employee_id: 'e3', benefit_plan_id: 'p2', status: 'active' },
    ],
    total: 3,
    truncated: false,
  };
}

function planOrder(): string[] {
  const table = screen.getByRole('table', { name: 'Monthly cost by plan' });
  return within(table)
    .getAllByRole('link')
    .map((link) => link.textContent ?? '');
}

describe('BenefitsHubPage', () => {
  it('finds enrollments, opens the matching record and exports visible coverage only', async () => {
    loadPlans();
    answers[ENROLLMENTS] = {
      items: [
        {
          id: 'n1',
          employee_id: 'e1',
          benefit_plan_id: 'p1',
          status: 'active',
          coverage_level: 'family',
          enrollment_date: '2999-01-01',
        },
        {
          id: 'n2',
          employee_id: 'e2',
          benefit_plan_id: 'p2',
          status: 'active',
          coverage_level: 'employee',
          enrollment_date: '2025-01-01',
        },
      ],
      total: 2,
      truncated: false,
    };
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: /Enrollment review/ }));
    fireEvent.change(screen.getByRole('combobox', { name: 'Coverage level' }), {
      target: { value: 'family' },
    });
    fireEvent.change(screen.getByRole('combobox', { name: 'Enrollment timing' }), {
      target: { value: 'scheduled' },
    });
    const table = within(screen.getByRole('table', { name: 'Enrollment review' }));
    expect(table.getByRole('link', { name: 'Ada Lovelace' }).getAttribute('href')).toContain(
      'record=n1',
    );
    expect(table.queryByText('Omar')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Download visible enrollments as CSV' }));
    const csv = await saved.mock.calls[0]![0].text();
    expect(csv).toContain('Ada Lovelace');
    expect(csv).toContain('2999-01-01');
    expect(csv).not.toContain('Omar');
  });

  it('does not show a new enrollment action or employee names without the corresponding grants', () => {
    loadPlans();
    denied.add('employees:view');
    denied.add('benefit_enrollments:create');
    renderHub();
    fireEvent.click(screen.getByRole('button', { name: /Enrollment review/ }));
    expect(screen.queryByText('Ada Lovelace')).toBeNull();
    expect(screen.queryByRole('link', { name: 'New enrollment' })).toBeNull();
  });

  it('shows scheduled enrollments separately and previews their effect on monthly costs', () => {
    loadPlans();
    answers[ENROLLMENTS] = {
      items: [
        {
          id: 'n1',
          employee_id: 'e1',
          benefit_plan_id: 'p1',
          status: 'active',
          enrollment_date: '2999-01-01',
        },
      ],
      total: 1,
      truncated: false,
    };
    renderHub();
    expect(screen.getByText('1 scheduled start')).toBeTruthy();
    const kpis = within(screen.getByLabelText('Benefits at a glance'));
    expect(kpis.getAllByText('$0.00').length).toBeGreaterThan(0);
    fireEvent.click(screen.getByRole('switch', { name: 'Include scheduled starts' }));
    expect(kpis.getAllByText('$200.00')).toHaveLength(2);
  });

  it('filters by tax treatment and keeps missing-plan warnings visible', () => {
    loadPlans();
    answers[PLANS] = {
      items: [{ ...plan('p1', 'Medical', 50, 150), pre_tax: true }],
      total: 3,
      truncated: true,
    };
    renderHub();
    fireEvent.change(screen.getByRole('combobox', { name: 'Tax treatment' }), {
      target: { value: 'pre-tax' },
    });
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find benefit plans' }), {
      target: { value: 'medical' },
    });
    expect(screen.getByText(/2 enrollments could not be matched/)).toBeTruthy();
    expect(planOrder()).toEqual(['Medical']);
  });

  it('projects quarterly costs without changing the monthly summary', () => {
    loadPlans();
    renderHub();
    fireEvent.click(screen.getByRole('switch', { name: 'Quarterly projection' }));
    const table = screen.getByRole('table', { name: 'Quarterly projection by plan' });
    expect(within(table).getByText('All plans').closest('tr')?.textContent).toContain('$720.00');
    expect(screen.getByText('Monthly cost')).toBeTruthy();
  });

  it('projects only matching plans and keeps the visible cost total separate from the hub', () => {
    loadPlans();
    renderHub();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find benefit plans' }), {
      target: { value: 'p2 dental' },
    });
    expect(planOrder()).toEqual(['Dental']);
    fireEvent.click(screen.getByRole('switch', { name: 'Annual projection' }));
    const table = screen.getByRole('table', { name: 'Annual projection by plan' });
    const total = within(table).getByText('Visible plans').closest('tr')!;
    expect(total.textContent).toContain('$480.00');
    expect(
      screen.getByRole('button', { name: 'Download Annual projection by plan as CSV' }),
    ).toBeTruthy();
    expect(screen.getByText('Monthly cost')).toBeTruthy();
  });

  it('flags enrollments missing a loaded plan in the cost breakdown', () => {
    loadPlans();
    answers[PLANS] = { items: [plan('p1', 'Medical', 50, 150)], total: 3, truncated: true };
    renderHub();
    expect(screen.getByText(/2 enrollments could not be matched/)).toBeTruthy();
    expect(screen.getByText('Visible plans')).toBeTruthy();
  });

  it('shows the cost table and no alert when both reads succeed', () => {
    renderHub();
    expect(screen.queryAllByRole('alert')).toHaveLength(0);
    expect(screen.getByRole('table', { name: 'Monthly cost by plan' })).toBeTruthy();
  });

  it('retries both reads from one card when plans and enrollments both fail', () => {
    failing.add(PLANS);
    failing.add(ENROLLMENTS);
    renderHub();
    const alerts = screen.getAllByRole('alert');
    expect(alerts).toHaveLength(1);
    expect(alerts[0]?.textContent).toContain('Plans could not load');
    expect(screen.queryByRole('table', { name: 'Monthly cost by plan' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads[PLANS]).toHaveBeenCalledTimes(1);
    expect(reloads[ENROLLMENTS]).toHaveBeenCalledTimes(1);
  });

  it('shows a failed enrollments read once, in place of the cost table', () => {
    failing.add(ENROLLMENTS);
    renderHub();
    const alerts = screen.getAllByRole('alert');
    expect(alerts).toHaveLength(1);
    expect(alerts[0]?.textContent).toContain('Enrollments could not load');
    expect(screen.queryByRole('table', { name: 'Monthly cost by plan' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads[ENROLLMENTS]).toHaveBeenCalledTimes(1);
    expect(reloads[PLANS]).not.toHaveBeenCalled();
  });

  it('keeps the figures and says so quietly when a refresh fails', () => {
    loadPlans();
    stale.add(ENROLLMENTS);
    renderHub();
    expect(screen.queryAllByRole('alert')).toHaveLength(0);
    const line = screen.getByText('Could not load the latest figures. Offline');
    expect(line.closest('[role="status"]')).not.toBeNull();
    expect(planOrder()).toEqual(['Medical', 'Dental', 'Gym']);
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads[PLANS]).toHaveBeenCalledTimes(1);
    expect(reloads[ENROLLMENTS]).toHaveBeenCalledTimes(1);
  });

  it('lists plans dearest first, sorts by a column, and says when the figures were read', () => {
    loadPlans();
    readAt.value = Date.now() - 5 * 60_000;
    renderHub();
    expect(planOrder()).toEqual(['Medical', 'Dental', 'Gym']);
    expect(screen.getByText(/^Updated/)).toBeTruthy();

    const byName = screen.getByRole('button', { name: 'Plan' });
    fireEvent.click(byName);
    expect(planOrder()).toEqual(['Dental', 'Gym', 'Medical']);
    expect(byName.closest('th')?.getAttribute('aria-sort')).toBe('ascending');
  });

  it('moves a row cursor with j and opens the plan with Enter', () => {
    loadPlans();
    renderHub();
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'j' });
    const table = screen.getByRole('table', { name: 'Monthly cost by plan' });
    expect(table.querySelector('[data-active="true"]')?.textContent).toContain('Dental');
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe(
      '/erp/benefits/plans?record=p2',
    );
  });

  it('lists the row cursor keys for the shortcuts sheet once plans are listed', () => {
    renderHub();
    expect(listedKeys()).toEqual([]);
    cleanup();
    loadPlans();
    renderHub();
    expect(listedKeys()).toEqual(
      expect.arrayContaining(['j Next row', 'k Previous row', 'Enter Open row']),
    );
  });

  it('keeps the way back to unenrolled plans when a refresh fails', () => {
    loadPlans();
    answers[ENROLLMENTS] = { items: [], total: 0, truncated: false };
    stale.add(ENROLLMENTS);
    renderHub();
    expect(screen.getByText('Could not load the latest figures. Offline')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Unenrolled plans' }));
    expect(screen.getByText('No plan has active enrollments')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show unenrolled plans' }));
    expect(planOrder()).toHaveLength(3);
  });

  it('still says enrollments are hidden from the role when a plans refresh fails', () => {
    loadPlans();
    denied.add('benefit_enrollments:view');
    stale.add(PLANS);
    renderHub();
    expect(screen.getByText('Could not load the latest figures. Offline')).toBeTruthy();
    expect(screen.getByText('Enrollments are not visible to you')).toBeTruthy();
  });

  it('announces how many plans are listed when unenrolled plans are hidden', async () => {
    loadPlans();
    answers[ENROLLMENTS] = {
      items: [{ id: 'n1', employee_id: 'e1', benefit_plan_id: 'p1', status: 'active' }],
      total: 1,
      truncated: false,
    };
    renderHub();
    fireEvent.click(screen.getByRole('switch', { name: 'Unenrolled plans' }));
    expect(planOrder()).toEqual(['Medical']);
    await waitFor(() =>
      expect(document.querySelector('[data-announcer="polite"]')?.textContent).toBe(
        '1 plan listed',
      ),
    );
  });

  it('hands focus to the switch when the empty state shows every plan again', async () => {
    loadPlans();
    answers[ENROLLMENTS] = { items: [], total: 0, truncated: false };
    renderHub();
    const unenrolled = screen.getByRole('switch', { name: 'Unenrolled plans' });
    fireEvent.click(unenrolled);
    expect(screen.getByText('No plan has active enrollments')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Show unenrolled plans' }));
    expect(planOrder()).toHaveLength(3);
    await waitFor(() =>
      expect(document.activeElement).toBe(screen.getByRole('switch', { name: 'Unenrolled plans' })),
    );
  });

  it('shows no-matching-plans during a stale refresh error and hides New enrollment without active plans', () => {
    answers[PLANS] = {
      items: [{ id: 'p-draft', name: 'Draft Only', plan_code: 'DR-1', status: 'draft' }],
      total: 1,
      truncated: false,
    };
    answers[ENROLLMENTS] = { items: [], total: 0, truncated: false };
    stale.add(ENROLLMENTS);
    renderHub();
    expect(screen.queryByRole('link', { name: 'New enrollment' })).toBeNull();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find benefit plans' }), {
      target: { value: 'nonexistent-plan-xyz' },
    });
    expect(screen.getByText('No matching plans')).toBeTruthy();
    expect(screen.getByRole('button', { name: 'Clear filters' })).toBeTruthy();
  });
});
