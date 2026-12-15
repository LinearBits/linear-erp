// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { addDays, localIsoDay } from '@erp/kit/days';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';

const COUNTS = 'entity:JobApplication:stage-counts';
const POSTINGS = 'entity:JobPosting:recruitment-all';
const RECENT = 'entity:JobApplication:recruitment-recent';
const SESSIONS = 'recruitment:interviews:1';

const state = vi.hoisted(() => ({
  failing: new Set<string>(),
  reloads: new Map<string, ReturnType<typeof vi.fn>>(),
  fixtures: new Map<string, unknown>(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    const failed = key !== null && state.failing.has(key);
    let reload = state.reloads.get(key ?? '');
    if (!reload) {
      reload = vi.fn();
      state.reloads.set(key ?? '', reload);
    }
    return {
      data: key && !failed ? state.fixtures.get(key) : undefined,
      error: failed ? 'Offline' : null,
      errorStatus: null,
      loading: false,
      updatedAt: failed ? null : Date.now() - 120_000,
      reload,
    };
  },
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => () => true }));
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
      <div>{actions}</div>
      {children}
    </section>
  ),
}));

import RecruitmentHubPage from './RecruitmentHubPage';

function seed() {
  state.fixtures.set(COUNTS, {
    applied: 3,
    screening: 2,
    interview: 1,
    offer: 1,
    hired: 2,
    rejected: 2,
  });
  state.fixtures.set(POSTINGS, [
    {
      id: 'p1',
      name: 'Backend engineer',
      department: 'Engineering',
      location: 'Cairo',
      status: 'active',
      postedDate: null,
      closingDate: null,
    },
  ]);
  state.fixtures.set(RECENT, {
    rows: [
      {
        id: 'a1',
        candidate: 'Ada Lovelace',
        email: 'ada@example.com',
        postingId: 'p1',
        status: 'screening',
        appliedDate: '2026-11-30',
        createdAt: '',
        updatedAt: '',
        fromLinearJobs: false,
        jobsHref: null,
      },
    ],
    total: 1,
  });
  state.fixtures.set(SESSIONS, {
    items: [
      {
        id: 's1',
        title: 'Interview — Ada',
        status: 'active',
        updatedAt: new Date(Date.now() - 5 * 60_000).toISOString(),
      },
    ],
    hasMore: false,
  });
}

afterEach(() => {
  cleanup();
  state.failing.clear();
  state.reloads.clear();
  state.fixtures.clear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

function renderHub() {
  seed();
  render(
    <MemoryRouter initialEntries={['/erp/recruitment']}>
      <RecruitmentHubPage />
    </MemoryRouter>,
  );
}

describe('RecruitmentHubPage', () => {
  it('shows the figures, open roles, latest candidates and live rooms once read', () => {
    renderHub();
    expect(screen.queryAllByRole('alert')).toHaveLength(0);
    expect(
      screen.getByRole('link', { name: /^Backend engineer Engineering/ }).getAttribute('href'),
    ).toMatch(/\/recruitment\/pipeline\?opening=p1$/);
    expect(screen.getByRole('link', { name: /Ada Lovelace/ })).toBeTruthy();
    const room = screen.getByRole('link', { name: /Interview — Ada/ });
    expect(within(room).getByText('5 min. ago')).toBeTruthy();
    expect(screen.getByText(/^Updated/)).toBeTruthy();
  });

  it('puts a compact retry where the figures go when stage counts fail', () => {
    state.failing.add(COUNTS);
    renderHub();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Could not load the pipeline.');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(state.reloads.get(COUNTS)).toHaveBeenCalledTimes(1);
    expect(screen.getByRole('link', { name: /^Backend engineer Engineering/ })).toBeTruthy();
  });

  it('offers one retry when the stage counts fail, though two places show the failure', () => {
    state.failing.add(COUNTS);
    renderHub();
    expect(screen.getByText('Stage counts could not load')).toBeTruthy();
    expect(screen.getAllByRole('button', { name: 'Try again' })).toHaveLength(1);
  });

  it('keeps a role that closes today open until the day has passed', () => {
    seed();
    const today = localIsoDay();
    const role = (state.fixtures.get(POSTINGS) as readonly object[])[0];
    state.fixtures.set(POSTINGS, [
      { ...role, closingDate: today },
      { ...role, id: 'p2', name: 'Designer', closingDate: addDays(today, -1) },
    ]);
    render(
      <MemoryRouter initialEntries={['/erp/recruitment']}>
        <RecruitmentHubPage />
      </MemoryRouter>,
    );
    const closesToday = screen.getByRole('link', { name: /^Backend engineer/ });
    expect(within(closesToday).queryByText('Closing date passed')).toBeNull();
    expect(within(closesToday).getByText(/^Closes /)).toBeTruthy();
    const closed = screen.getByRole('link', { name: /^Designer/ });
    expect(within(closed).getByText('Closing date passed')).toBeTruthy();
  });

  it('retries a failed openings read from its own section', () => {
    state.failing.add(POSTINGS);
    renderHub();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Openings could not load');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(state.reloads.get(POSTINGS)).toHaveBeenCalledTimes(1);
  });
});
