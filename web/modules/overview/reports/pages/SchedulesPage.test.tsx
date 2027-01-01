// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { resetTemplateLibrariesForTests } from '@/lib/templates';
import type { SchedulesPageData } from '../lib/schedules';
import SchedulesPage from './SchedulesPage';

const call = vi.hoisted(() => vi.fn());
const state = vi.hoisted(() => ({
  can: (_: string) => true,
  page: undefined as unknown,
  runs: undefined as unknown,
  error: null as string | null,
  reload: vi.fn(),
}));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: call }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string) => ({
    data: key.startsWith('fn:listReportScheduleRuns:') ? state.runs : state.page,
    loading: false,
    error: state.error,
    updatedAt: null,
    reload: state.reload,
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({ useErpCan: () => state.can }));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children, actions }: { children: ReactNode; actions: ReactNode }) => (
    <div>
      <header>{actions}</header>
      {children}
    </div>
  ),
}));

const empty: SchedulesPageData = {
  schedules: [],
  reports: [
    { id: 'sales', title: 'Sales', days: 'span' },
    { id: 'low_stock', title: 'Low stock', days: 'now' },
  ],
  time_zone: 'Africa/Cairo',
  email_ready: true,
};
const one: SchedulesPageData = {
  ...empty,
  schedules: [
    {
      id: 's1',
      name: 'Morning sales',
      report: 'sales',
      period: 'yesterday',
      frequency: 'daily',
      time: '07:00',
      time_zone: 'Africa/Cairo',
      recipients: ['owner@example.com'],
      active: true,
      runs_as: 'Mona Adel',
      next_run_at: '2026-12-23T05:00:00Z',
      last_run: {
        id: 'r1',
        due_at: '2026-12-22T05:00:00Z',
        created_at: '2026-12-22T05:00:01Z',
        failed: true,
        error: 'The person it runs as may no longer read this report.',
        asked: false,
        deliveries: [],
      },
    },
  ],
};
const show = (path = '/erp/reports/schedules') =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <SchedulesPage />
    </MemoryRouter>,
  );

beforeEach(() => {
  window.localStorage.clear();
  resetTemplateLibrariesForTests();
  state.can = () => true;
  state.page = empty;
  state.runs = undefined;
  state.error = null;
  call.mockResolvedValue({});
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it('finds failed deliveries by recipient without putting addresses in the URL', () => {
  state.page = one;
  show();
  fireEvent.change(screen.getByPlaceholderText('Name, report or recipient'), {
    target: { value: 'owner@' },
  });
  fireEvent.change(screen.getByLabelText('Schedule status'), { target: { value: 'failed' } });
  expect(screen.getByText('Morning sales')).toBeTruthy();
  fireEvent.change(screen.getByLabelText('Schedule status'), { target: { value: 'paused' } });
  expect(screen.getByText('No matching schedules')).toBeTruthy();
});

it('copies a schedule into a paused draft with no recipients', () => {
  state.page = one;
  show();
  fireEvent.click(screen.getByRole('button', { name: 'Duplicate Morning sales' }));
  const form = within(screen.getByRole('dialog', { name: 'New email schedule' }));
  fireEvent.click(form.getByRole('tab', { name: /Recipients/i }));
  expect(form.getByLabelText(/^Send to/)).toHaveProperty('value', '');
  expect(
    form.getByRole('switch', { name: /Send it on schedule/ }).getAttribute('aria-checked'),
  ).toBe('false');
  expect(call).not.toHaveBeenCalled();
});

it('adds a schedule for the report the person came from', async () => {
  show('/erp/reports/schedules?new=low_stock');
  const form = within(screen.getByRole('dialog', { name: 'New email schedule' }));
  expect(form.getByLabelText(/^Report/)).toHaveProperty('value', 'low_stock');
  expect(form.getByDisplayValue('How things stand when it is sent')).toBeTruthy();
  fireEvent.click(form.getByRole('button', { name: 'Add schedule' }));
  await form.findByText('Add at least one email address.');
  expect(call).not.toHaveBeenCalled();

  fireEvent.click(form.getByRole('tab', { name: /Cadence/i }));
  fireEvent.click(form.getByRole('button', { name: 'Every week' }));
  fireEvent.click(
    within(form.getByRole('radiogroup', { name: /^On$/ })).getByRole('radio', { name: 'Sun' }),
  );
  fireEvent.click(form.getByRole('button', { name: /Next: Recipients/i }));
  fireEvent.change(form.getByLabelText(/^Send to/), {
    target: { value: 'owner@example.com, books@example.com' },
  });
  fireEvent.click(form.getByRole('button', { name: 'Add schedule' }));
  await waitFor(() =>
    expect(call).toHaveBeenCalledWith(
      'saveReportSchedule',
      expect.objectContaining({
        new: true,
        id: expect.stringMatching(/^[0-9a-f-]{36}$/),
        report: 'low_stock',
        frequency: 'weekly',
        weekday: 0,
        time_zone: 'Africa/Cairo',
        recipients: ['owner@example.com', 'books@example.com'],
      }),
    ),
  );
  await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  expect(state.reload).toHaveBeenCalled();
});

it('keeps the form and its id when saving fails', async () => {
  call.mockRejectedValueOnce(new Error('Your role does not let you read this report.'));
  show('/erp/reports/schedules?new=sales');
  fireEvent.click(screen.getByRole('tab', { name: /Recipients/i }));
  fireEvent.change(screen.getByLabelText(/^Send to/), { target: { value: 'a@example.com' } });
  fireEvent.click(screen.getByRole('button', { name: 'Add schedule' }));
  await screen.findByText('Your role does not let you read this report.');
  fireEvent.click(screen.getByRole('button', { name: 'Add schedule' }));
  await waitFor(() => expect(call).toHaveBeenCalledTimes(2));
  expect(call.mock.calls[1]?.[1]).toEqual(call.mock.calls[0]?.[1]);
});

it('says why the last email did not go, and sends one only after a second thought', async () => {
  state.page = one;
  show();
  expect(screen.getByText('Sales: the day before')).toBeTruthy();
  expect(screen.getByText('Not sent')).toBeTruthy();
  expect(screen.getByText(/may no longer read this report/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Send Morning sales now' }));
  expect(screen.getByText(/It goes to owner@example.com at once/)).toBeTruthy();
  expect(call).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Send now' }));
  await waitFor(() =>
    expect(call).toHaveBeenCalledWith('sendReportSchedule', {
      id: 's1',
      request_id: expect.stringMatching(/^[0-9a-f-]{36}$/),
    }),
  );
});

it('pauses with the switch and deletes after asking', async () => {
  state.page = one;
  show();
  fireEvent.click(screen.getByRole('switch', { name: /send Morning sales on schedule/ }));
  await waitFor(() =>
    expect(call).toHaveBeenCalledWith('setReportScheduleActive', { id: 's1', active: false }),
  );
  fireEvent.click(await screen.findByRole('button', { name: 'Delete Morning sales' }));
  expect(call).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole('button', { name: 'Delete' }));
  await waitFor(() => expect(call).toHaveBeenCalledWith('deleteReportSchedule', { id: 's1' }));
});

it('lists the past emails with each address', () => {
  state.page = one;
  state.runs = {
    runs: [
      {
        id: 'r2',
        due_at: '2026-12-21T05:00:00Z',
        created_at: '2026-12-21T05:00:01Z',
        date_from: '2026-12-20',
        date_to: '2026-12-20',
        failed: false,
        asked: true,
        deliveries: [{ to: 'owner@example.com', status: 'sent', send_at: '2026-12-21T05:00:01Z' }],
      },
    ],
  };
  show();
  fireEvent.click(screen.getByRole('button', { name: 'Past emails of Morning sales' }));
  const sheet = within(screen.getByRole('dialog', { name: 'Past emails' }));
  expect(sheet.getByText('Sent to 1 address')).toBeTruthy();
  expect(sheet.getByText(/sent by hand/)).toBeTruthy();
  expect(sheet.getByText('owner@example.com')).toBeTruthy();
});

it('only shows the schedules to somebody who may not export reports', () => {
  state.can = (permission) => permission !== 'reports:export';
  state.page = one;
  show('/erp/reports/schedules?new=sales');
  expect(screen.queryByRole('dialog')).toBeNull();
  expect(screen.queryByRole('button', { name: 'New schedule' })).toBeNull();
  expect(screen.queryByRole('button', { name: /^(Send|Change|Delete)/ })).toBeNull();
  expect(screen.queryByRole('switch')).toBeNull();
  expect(screen.getByRole('button', { name: 'Past emails of Morning sales' })).toBeTruthy();
});

it('says when the server cannot send email, and when the list cannot be read', () => {
  state.page = { ...one, email_ready: false };
  show();
  expect(screen.getByText('Nothing can be sent yet')).toBeTruthy();
  expect(screen.getByRole('button', { name: 'Send Morning sales now' })).toHaveProperty(
    'disabled',
    true,
  );
  cleanup();
  state.page = undefined;
  state.error = 'The server is unavailable';
  show();
  expect(screen.getByText('Could not load the schedules.')).toBeTruthy();
});

it('fills a new schedule from a ready one, leaving who gets it to the person', async () => {
  show();
  fireEvent.click(screen.getAllByRole('button', { name: 'Ready schedules' })[0]!);
  const gallery = within(screen.getByRole('dialog', { name: 'Ready schedules' }));
  // Only for the reports this person may send.
  expect(gallery.queryByRole('button', { name: 'Tax to declare' })).toBeNull();
  fireEvent.click(gallery.getByRole('button', { name: 'Sales of the week' }));

  const form = within(screen.getByRole('dialog', { name: 'New email schedule' }));
  expect(form.getByLabelText(/^Report/)).toHaveProperty('value', 'sales');
  expect(form.getByLabelText(/^Days it covers/)).toHaveProperty('value', 'last_7_days');
  fireEvent.click(form.getByRole('button', { name: /Next: Cadence/i }));
  expect(form.getByLabelText(/^At/)).toHaveProperty('value', '08:00');
  fireEvent.click(form.getByRole('button', { name: /Next: Recipients/i }));
  expect(form.getByLabelText(/^Send to/)).toHaveProperty('value', '');
  fireEvent.click(form.getByRole('button', { name: 'Add schedule' }));
  await form.findByText('Add at least one email address.');
  expect(call).not.toHaveBeenCalled();
});

it('keeps a schedule as a template without the addresses', async () => {
  state.page = one;
  show();
  fireEvent.click(screen.getByRole('button', { name: 'Change Morning sales' }));
  fireEvent.click(screen.getByRole('button', { name: 'Save as template' }));
  const dialog = within(await screen.findByRole('dialog', { name: 'Save as template' }));
  expect(dialog.queryByText(/owner@example.com/)).toBeNull();
  fireEvent.click(dialog.getByRole('button', { name: /^Save/ }));
  await waitFor(() =>
    expect(screen.queryByRole('dialog', { name: 'Save as template' })).toBeNull(),
  );
  expect(JSON.stringify({ ...window.localStorage })).toContain('Morning sales');
  expect(JSON.stringify({ ...window.localStorage })).not.toContain('owner@example.com');
});
