// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { callErpFunction } from '@erp-platform/api/client';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const GOALS = 'entity:PerformanceGoal:performance-hub';
const REVIEWS = 'entity:PerformanceReview:performance-hub';
const failing = new Set<string>();
const stale = new Set<string>();
const reloads: Record<string, ReturnType<typeof vi.fn>> = { [GOALS]: vi.fn(), [REVIEWS]: vi.fn() };
const answers: Record<string, unknown> = {
  [GOALS]: {
    items: [
      {
        id: 'g1',
        employee_id: 'e1',
        name: 'Grow sales',
        metric: 'Monthly sales',
        target_value: 1500.5,
        due_date: '2020-01-31',
        status: 'active',
        created_at: '2019-12-01',
      },
    ],
    total: 1,
    truncated: false,
  },
  [REVIEWS]: {
    items: [
      {
        id: 'r1',
        employee_id: 'e1',
        reviewer_id: 'e2',
        review_period_start: '2026-01-01',
        review_period_end: '2026-06-30',
        overall_score: 4,
        status: 'submitted',
      },
      {
        id: 'r2',
        employee_id: 'e2',
        reviewer_id: 'e1',
        review_period_start: '2025-01-01',
        review_period_end: '2025-12-31',
        overall_score: 2,
        status: 'approved',
      },
    ],
    total: 2,
    truncated: false,
  },
  'fn:getPerformanceReviewActor:hub': { employee_id: '' },
};

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const failed = key !== null && failing.has(key);
    return {
      data: key && !failed ? answers[key] : undefined,
      error: failed || (key !== null && stale.has(key)) ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      updatedAt: key ? Date.now() - 60_000 : null,
      reload: (key && reloads[key]) ?? vi.fn(),
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn(), listEntities: vi.fn() }));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
vi.mock('@erp/hooks/useRefLabels', () => ({
  useRefLabels: () =>
    new Map([
      ['e1', 'Ana Ruiz'],
      ['e2', 'Bo Chen'],
    ]),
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

import PerformanceHubPage from './PerformanceHubPage';

afterEach(() => {
  cleanup();
  failing.clear();
  stale.clear();
  for (const reload of Object.values(reloads)) reload.mockClear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function Where() {
  const location = useLocation();
  return (
    <output aria-label="Location" data-key={location.key}>
      {location.search}
    </output>
  );
}

function renderHub(url = '/erp/performance') {
  render(
    <MemoryRouter initialEntries={[url]}>
      <PerformanceHubPage />
      <Where />
    </MemoryRouter>,
  );
}

describe('PerformanceHubPage', () => {
  it('shows goals to watch, scores, and the review cycle once both reads land', () => {
    renderHub();
    expect(screen.queryAllByRole('alert')).toHaveLength(0);
    const goals = screen.getByRole('region', { name: /Goals to watch/ });
    expect(within(goals).getByText('Grow sales')).toBeTruthy();
    expect(within(goals).getByText(/Monthly sales, target 1,500\.5/)).toBeTruthy();
    expect(screen.getByRole('region', { name: /Review cycle/ })).toBeTruthy();
    expect(screen.getByRole('heading', { name: /^Scores/ })).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('reads the review period from the URL and keeps a new choice in history', () => {
    renderHub('/erp/performance?period=2025');
    expect(screen.getByRole('heading', { name: /Scores, reviews ending 2025/ })).toBeTruthy();
    const period = screen.getByRole('group', { name: 'Review period' });
    fireEvent.click(within(period).getByRole('button', { name: /^2026/ }));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('?period=2026');
    expect(screen.getByRole('heading', { name: /Scores, reviews ending 2026/ })).toBeTruthy();
    fireEvent.click(within(period).getByRole('button', { name: /^All/ }));
    expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('');
  });

  it('adds no history entry when the chosen period is picked again, and prints it as a parameter', () => {
    renderHub('/erp/performance?period=2025');
    const where = screen.getByRole('status', { name: 'Location' });
    const key = where.dataset['key'];
    const period = screen.getByRole('group', { name: 'Review period' });
    fireEvent.click(within(period).getByRole('button', { name: /^2025/ }));
    expect(where.textContent).toBe('?period=2025');
    expect(where.dataset['key']).toBe(key);
    expect(screen.getByRole('group', { name: 'Review filters' }).dataset['print']).toBe('params');
  });

  it('keeps the figures and says so quietly when a refresh fails', () => {
    stale.add(REVIEWS);
    renderHub();
    expect(screen.queryAllByRole('alert')).toHaveLength(0);
    const line = screen.getByText('Could not load the latest figures. Offline');
    expect(line.closest('[role="status"]')).not.toBeNull();
    expect(screen.getByRole('region', { name: /Review cycle/ })).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }));
    expect(reloads[GOALS]).toHaveBeenCalledTimes(1);
    expect(reloads[REVIEWS]).toHaveBeenCalledTimes(1);
  });

  it('says when it could not tell which reviews are your own', () => {
    failing.add('fn:getPerformanceReviewActor:hub');
    renderHub();
    expect(screen.getByText(/Could not load which reviews are yours/)).toBeTruthy();
  });

  it('offers every year when the review cycle spans more than four', () => {
    const original = answers[REVIEWS];
    answers[REVIEWS] = {
      items: [2022, 2023, 2024, 2025, 2026].map((year) => ({
        id: String(year),
        employee_id: 'e1',
        reviewer_id: 'e2',
        review_period_start: `${year}-01-01`,
        review_period_end: `${year}-12-31`,
        overall_score: 4,
        status: 'approved',
      })),
      total: 5,
      truncated: false,
    };
    try {
      renderHub('/erp/performance?period=2022');
      expect(screen.getByRole('heading', { name: /Scores, reviews ending 2022/ })).toBeTruthy();
      const period = screen.getByRole('combobox', { name: 'Review period' });
      fireEvent.change(period, { target: { value: '2023' } });
      expect(screen.getByRole('status', { name: 'Location' }).textContent).toBe('?period=2023');
    } finally {
      answers[REVIEWS] = original;
    }
  });

  it('keeps the reviews when the goals fail, with a retry in the goals panel', () => {
    failing.add(GOALS);
    renderHub();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Goals could not load');
    expect(screen.getByRole('region', { name: /Review cycle/ })).toBeTruthy();
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(reloads[GOALS]).toHaveBeenCalledTimes(1);
    expect(reloads[REVIEWS]).not.toHaveBeenCalled();
  });

  it('locks transitions on an in-flight review card until its save finishes', async () => {
    const callMock = vi.mocked(callErpFunction);
    callMock.mockReset();
    let resolveMove!: () => void;
    callMock.mockImplementationOnce(
      () =>
        new Promise<void>((resolve) => {
          resolveMove = resolve;
        }),
    );
    const original = answers[REVIEWS];
    answers[REVIEWS] = {
      items: [
        {
          id: 'r-draft',
          employee_id: 'e1',
          reviewer_id: 'e2',
          review_period_start: '2026-01-01',
          review_period_end: '2026-06-30',
          overall_score: 4,
          status: 'draft',
        },
      ],
      total: 1,
      truncated: false,
    };
    try {
      renderHub();
      const card = document.querySelector('[data-board-card="r-draft"]') as HTMLElement;
      fireEvent.change(within(card).getByLabelText('Move to another stage'), {
        target: { value: 'submitted' },
      });
      fireEvent.click(within(card).getByRole('button', { name: 'Move' }));
      expect(callMock).toHaveBeenCalledTimes(1);
      // Wait for moved + movingIds state update: card moves column and hides further moves while saving.
      await waitFor(() => {
        const updatedCard = document.querySelector('[data-board-card="r-draft"]') as HTMLElement;
        expect(within(updatedCard).queryByLabelText('Move to another stage')).toBeNull();
      });
      resolveMove();
      await waitFor(() => {
        const settledCard = document.querySelector('[data-board-card="r-draft"]') as HTMLElement;
        expect(within(settledCard).getByLabelText('Move to another stage')).toBeTruthy();
      });
    } finally {
      answers[REVIEWS] = original;
    }
  });
});
