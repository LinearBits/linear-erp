// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { JournalSchedules } from '../lib/journalSchedule';

const mocks = vi.hoisted(() => ({
  call: vi.fn<(...args: unknown[]) => Promise<unknown>>(),
  reload: vi.fn(),
  resource: { data: undefined as unknown, error: null as unknown },
  refused: new Set<string>(),
}));

vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: () => ({ ...mocks.resource, loading: false, reload: mocks.reload, updatedAt: 1 }),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCurrency: () => 'USD',
  useErpCan: () => (permission: string) => !mocks.refused.has(permission),
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ actions, children }: { actions?: ReactNode; children: ReactNode }) => (
    <main>
      {actions}
      {children}
    </main>
  ),
}));

import RecurringJournalsPage from './RecurringJournalsPage';

const SCHEDULES: JournalSchedules = {
  today: '2026-03-10',
  unposted: [
    {
      journal_id: 'copy-1',
      description: 'Rent',
      status: 'draft',
      journal_date: '2026-02-28',
      amount: 100,
      problem: 'This copy was not posted by itself: the period is closed',
    },
    {
      journal_id: 'copy-2',
      description: 'Interest',
      status: 'pending',
      journal_date: '2026-02-28',
      amount: 40,
    },
  ],
  repeating: [
    {
      journal_id: 'rent',
      description: 'Rent',
      status: 'posted',
      journal_date: '2026-01-31',
      amount: 100,
      frequency: 'monthly',
      next_date: '2026-03-31',
      auto_post: true,
    },
    {
      journal_id: 'insurance',
      description: 'Insurance',
      status: 'posted',
      journal_date: '2025-01-31',
      amount: 50,
      frequency: 'monthly',
      end_date: '2025-12-31',
      finished: true,
    },
  ],
  reversals: [
    {
      journal_id: 'accrual',
      description: 'Power accrual',
      status: 'posted',
      journal_date: '2026-02-28',
      amount: 75,
      reverse_on: '2026-03-01',
    },
  ],
};

const show = () =>
  render(
    <MemoryRouter>
      <RecurringJournalsPage />
    </MemoryRouter>,
  );

describe('RecurringJournalsPage', () => {
  beforeEach(() => {
    mocks.call.mockResolvedValue({ success: true, message: 'JE-1' });
    mocks.resource = { data: SCHEDULES, error: null };
    mocks.refused.clear();
  });
  afterEach(() => {
    cleanup();
    vi.clearAllMocks();
  });

  it('lists what waits, repeats and reverses, with the reason a copy was held back', () => {
    show();
    const waiting = within(screen.getByRole('table', { name: 'Copies waiting to be posted' }));
    expect(waiting.getByText(/the period is closed/)).toBeTruthy();
    expect(waiting.getByText('Waiting for approval')).toBeTruthy();
    const repeating = within(screen.getByRole('table', { name: 'Journals that repeat' }));
    expect(repeating.getByText('Posted by themselves')).toBeTruthy();
    expect(repeating.getByText('Finished')).toBeTruthy();
    expect(
      within(screen.getByRole('table', { name: 'Journals set to reverse' }))
        .getByRole('link', { name: 'Power accrual' })
        .getAttribute('href'),
    ).toContain('id=accrual');
  });

  it('finds schedules by issue and separates overdue copies from upcoming repeats', () => {
    show();
    fireEvent.change(screen.getByRole('searchbox', { name: 'Find scheduled journals' }), {
      target: { value: 'closed' },
    });
    expect(screen.getByText(/period is closed/)).toBeTruthy();
    expect(screen.queryByText('Interest')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    fireEvent.change(screen.getByLabelText('Due date'), { target: { value: 'due' } });
    expect(screen.queryByText('Posted by themselves')).toBeNull();
    expect(screen.getByText('Waiting for approval')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Due date'), { target: { value: 'week' } });
    expect(screen.queryByText('Waiting for approval')).toBeNull();
  });

  it('blocks stale actions and exports when a refresh fails', () => {
    mocks.resource = { data: SCHEDULES, error: 'Offline' };
    show();
    expect(screen.getByRole('button', { name: /^Post Rent/ })).toHaveProperty('disabled', true);
    expect(screen.getByRole('button', { name: 'Stop repeating Rent' })).toHaveProperty(
      'disabled',
      true,
    );
    expect(
      screen.getByRole('button', { name: /Download Recurring journals .* as CSV/ }),
    ).toHaveProperty('disabled', true);
  });

  it('posts a waiting copy, and says why when it cannot', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: /^Post Rent/ }));
    await waitFor(() => expect(mocks.reload).toHaveBeenCalled());
    expect(mocks.call).toHaveBeenCalledWith('postJournal', { journal_id: 'copy-1' });
    mocks.call.mockRejectedValueOnce(new Error('posting date falls in a closed fiscal period'));
    fireEvent.click(screen.getByRole('button', { name: /^Post Rent/ }));
    expect(await screen.findByText(/Rent: posting date falls in a closed/)).toBeTruthy();
  });

  it('stops a repeat after asking', async () => {
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Stop repeating Rent' }));
    expect(mocks.call).not.toHaveBeenCalled();
    fireEvent.click(await screen.findByRole('button', { name: 'Stop repeating' }));
    await waitFor(() =>
      expect(mocks.call).toHaveBeenCalledWith('stopJournalRecurrence', { journal_id: 'rent' }),
    );
  });

  it('offers no steps to a reader, and explains an empty page', () => {
    mocks.refused.add('journalentry:create').add('journalentry:edit');
    const { unmount } = show();
    expect(screen.queryByRole('button', { name: /^Post Rent/ })).toBeNull();
    expect(screen.queryByRole('button', { name: /^Stop repeating/ })).toBeNull();
    unmount();
    mocks.resource = {
      data: { today: '2026-03-10', repeating: [], unposted: [], reversals: [] },
      error: null,
    };
    show();
    expect(screen.getByText('No journal repeats yet')).toBeTruthy();
    expect(screen.queryByText('Copies to post')).toBeNull();
  });

  it('says when the list could not be read', () => {
    mocks.resource = { data: undefined, error: 'offline' };
    show();
    expect(screen.getByText('Could not load the repeating journals')).toBeTruthy();
  });
});
