// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter, useLocation } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { DEFAULT_ERP_PREFS, updateErpPrefs } from '@erp/hooks/useErpPrefs';
import type { InterviewSession } from '../lib/data';

const SESSIONS = 'recruitment:interviews:1';

const state = vi.hoisted(() => ({
  failing: new Set<string>(),
  reloads: new Map<string, ReturnType<typeof vi.fn>>(),
  fixtures: new Map<string, unknown>(),
}));

vi.mock('@erp-platform/api/client', () => ({
  erpRequest: vi.fn(),
  listEntities: vi.fn(),
  fetchEntitiesById: vi.fn(),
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
      updatedAt: failed ? null : Date.now(),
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

import InterviewsPage from './InterviewsPage';

function room(id: string, title: string, status: string): InterviewSession {
  return {
    id,
    title,
    status,
    jobApplicationId: '',
    guestToken: '',
    guestLinkEnabled: false,
    guestLinkExpiresAt: '',
    canvasLocked: false,
    canvas: {},
    recommendation: '',
    notes: '',
    questions: 0,
    questionList: [],
    rubric: [{ id: 'c1', label: 'Depth', score: 0, comment: '' }],
    createdAt: '2026-11-30T10:00:00Z',
    updatedAt: '2026-11-30T10:00:00Z',
    endedAt: '',
  };
}

function seed(items: readonly InterviewSession[]) {
  state.fixtures.set(SESSIONS, { items, hasMore: false });
  for (const item of items) state.fixtures.set(`recruitment:interviews:detail:${item.id}`, item);
  state.fixtures.set('entity:JobApplication:interview-candidates', { rows: [], total: 0 });
}

function Search() {
  const location = useLocation();
  return (
    <>
      <output data-testid="search">{location.search}</output>
      <output data-testid="path">{location.pathname}</output>
    </>
  );
}

function renderPage(url = '/erp/recruitment/interviews') {
  render(
    <MemoryRouter initialEntries={[url]}>
      <InterviewsPage />
      <Search />
    </MemoryRouter>,
  );
}

afterEach(() => {
  cleanup();
  state.failing.clear();
  state.reloads.clear();
  state.fixtures.clear();
  updateErpPrefs(() => DEFAULT_ERP_PREFS);
});

describe('InterviewsPage', () => {
  it('finds a room by name and keeps the same search in the day view', () => {
    seed([room('s1', 'Interview — Ada', 'active'), room('s2', 'Interview — Bo', 'ended')]);
    renderPage();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search interviews on this page' }), {
      target: { value: 'ADA' },
    });
    expect(screen.queryByText('Interview — Bo')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'By day' }));
    expect(screen.getByRole('button', { name: /Interview — Ada/ })).toBeTruthy();
    expect(screen.queryByText('Interview — Bo')).toBeNull();
  });

  it('shows only ended interviews awaiting a recommendation', () => {
    seed([
      room('s1', 'Ada', 'active'),
      room('s2', 'Bo', 'ended'),
      {
        ...room('s3', 'Cy', 'ended'),
        recommendation: 'hire',
      },
    ]);
    renderPage();
    fireEvent.click(screen.getByRole('switch', { name: 'Live rooms only' }));
    fireEvent.click(screen.getByRole('button', { name: 'Needs recommendation' }));
    expect(screen.getByText('Bo')).toBeTruthy();
    expect(screen.queryByText('Ada')).toBeNull();
    expect(screen.queryByText('Cy')).toBeNull();
  });

  it('filters by usable guest links and hides the copy action for expired links', () => {
    seed([
      { ...room('s1', 'Ada', 'active'), guestLinkEnabled: true },
      {
        ...room('s2', 'Bo', 'active'),
        guestLinkEnabled: true,
        guestToken: 'expired',
        guestLinkExpiresAt: '2020-01-01T00:00:00Z',
      },
    ]);
    renderPage('/erp/recruitment/interviews?session=s2');
    const details = within(screen.getByRole('dialog', { name: 'Bo' }));
    expect(details.getByText('Expired')).toBeTruthy();
    expect(details.queryByRole('button', { name: 'Copy guest link' })).toBeNull();
    fireEvent.click(details.getByRole('button', { name: 'Close panel' }));
    fireEvent.click(screen.getByRole('button', { name: 'Guest links on' }));
    expect(screen.getByText('Ada')).toBeTruthy();
    expect(screen.queryByText('Bo')).toBeNull();
  });

  it('lists the rooms on the page with when each last changed', () => {
    seed([room('s1', 'Interview — Ada', 'active'), room('s2', 'Interview — Bo', 'ended')]);
    renderPage();
    const table = screen.getByRole('table', { name: 'Interview rooms' });
    expect(within(table).getByText('Interview — Ada')).toBeTruthy();
    expect(within(table).getByText('Interview — Bo')).toBeTruthy();
    expect(within(table).getAllByRole('time')).toHaveLength(2);
    expect(screen.getByText('2 rooms on this page')).toBeTruthy();
  });

  it('opens a room from the keyboard cursor', () => {
    seed([room('s1', 'Interview — Ada', 'active'), room('s2', 'Interview — Bo', 'ended')]);
    renderPage();
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'j' });
    fireEvent.keyDown(document.body, { key: 'Enter' });
    expect(screen.getByTestId('search').textContent).toBe('?session=s2');
  });

  it('opens the create sheet with n and points at the title when it is left blank', async () => {
    seed([room('s1', 'Interview — Ada', 'active')]);
    renderPage();
    fireEvent.keyDown(document.body, { key: 'n' });
    const sheet = screen.getByRole('dialog', { name: 'New interview' });

    fireEvent.click(within(sheet).getByRole('button', { name: 'Create interview' }));
    const title = within(sheet).getByRole('textbox', { name: 'Title' });
    await waitFor(() => expect(title.getAttribute('aria-invalid')).toBe('true'));
    await waitFor(() => expect(document.activeElement).toBe(title));
    expect(within(sheet).getByRole('alert').textContent).toBe(
      'Give the interview a title, or pick the candidate it is for.',
    );
  });

  it('asks before a typed new interview is thrown away', async () => {
    seed([room('r1', 'Onsite', 'scheduled')]);
    renderPage();
    fireEvent.click(screen.getAllByRole('button', { name: 'New interview' })[0]!);
    const sheet = await screen.findByRole('dialog', { name: 'New interview' });
    fireEvent.change(within(sheet).getByRole('textbox', { name: /Title/ }), {
      target: { value: 'Final round' },
    });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Cancel' }));
    expect(await screen.findByRole('button', { name: 'Keep editing' })).toBeTruthy();
    expect(screen.getByDisplayValue('Final round')).toBeTruthy();
  });

  it('opens a room from the day view and keeps the view in the URL', () => {
    seed([room('s1', 'Interview — Ada', 'active')]);
    renderPage('/erp/recruitment/interviews?view=days');
    const days = screen.getByRole('list', { name: 'Interviews by day' });
    fireEvent.click(within(days).getByRole('button', { name: /Interview — Ada/ }));
    expect(screen.getByTestId('search').textContent).toBe('?view=days&session=s1');
    expect(screen.getByRole('dialog', { name: 'Interview — Ada' })).toBeTruthy();
  });

  it('reads an empty ?session= as no room open', () => {
    seed([room('s1', 'Interview — Ada', 'active')]);
    renderPage('/erp/recruitment/interviews?session=');
    expect(screen.queryByRole('dialog')).toBeNull();
  });

  it('says when “Live rooms only” hides every room, with a way back', () => {
    seed([room('s2', 'Interview — Bo', 'ended')]);
    renderPage();
    fireEvent.click(screen.getByRole('switch', { name: 'Live rooms only' }));
    expect(screen.getByText('No live rooms on this page')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'Show ended rooms' }));
    expect(screen.getByText('Interview — Bo')).toBeTruthy();
  });

  it('retries a failed read', () => {
    state.failing.add(SESSIONS);
    renderPage();
    const alert = screen.getByRole('alert');
    expect(alert.textContent).toContain('Interviews could not load');
    fireEvent.click(within(alert).getByRole('button', { name: 'Try again' }));
    expect(state.reloads.get(SESSIONS)).toHaveBeenCalledTimes(1);
  });

  it('asks before closing a room with an unsaved scorecard', () => {
    seed([room('s1', 'Interview — Ada', 'active')]);
    renderPage('/erp/recruitment/interviews?session=s1');
    const sheet = screen.getByRole('dialog', { name: 'Interview — Ada' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Depth: 4 of 5' }));

    fireEvent.click(within(sheet).getByRole('button', { name: 'Close panel' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    expect(screen.getByTestId('search').textContent).toBe('?session=s1');

    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(screen.getByTestId('search').textContent).toBe('');
  });

  it('asks before leaving for the live room with an unsaved scorecard', () => {
    seed([room('s1', 'Interview — Ada', 'active')]);
    renderPage('/erp/recruitment/interviews?session=s1');
    const sheet = screen.getByRole('dialog', { name: 'Interview — Ada' });
    fireEvent.click(within(sheet).getByRole('button', { name: 'Depth: 4 of 5' }));

    fireEvent.click(within(sheet).getByRole('link', { name: 'Open live room' }));
    const ask = screen.getByRole('alertdialog', { name: 'Discard changes?' });
    expect(screen.getByTestId('path').textContent).toBe('/erp/recruitment/interviews');

    fireEvent.click(within(ask).getByRole('button', { name: 'Discard changes' }));
    expect(screen.getByTestId('path').textContent).toMatch(/\/interviews\/s1\/canvas$/);
  });

  it('keeps the page number in the URL', () => {
    state.fixtures.set('recruitment:interviews:2', {
      items: [room('s9', 'Interview — Cy', 'active')],
      hasMore: false,
    });
    renderPage('/erp/recruitment/interviews?page=2');
    expect(screen.getByText('Interview — Cy')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Previous' }));
    expect(screen.getByTestId('search').textContent).toBe('');
  });
});
