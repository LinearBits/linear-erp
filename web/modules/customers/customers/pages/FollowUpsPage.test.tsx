/** @vitest-environment happy-dom */
import type { ReactNode } from 'react';
import { act, cleanup, fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, describe, expect, it, vi } from 'vitest';

const mocks = vi.hoisted(() => ({
  call: vi.fn(),
  data: undefined as unknown,
  error: null as string | null,
  keys: [] as (string | null)[],
}));
vi.mock('@linearbits/sdk/ui', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@linearbits/sdk/ui')>()),
  useToast: () => ({ push: vi.fn() }),
}));
vi.mock('@erp-platform/api/useErpResource', () => ({
  invalidateErpResources: vi.fn(),
  useErpResource: (key: string | null) => {
    mocks.keys.push(key);
    return {
      data: mocks.data,
      error: mocks.error,
      errorStatus: null,
      loading: false,
      reload: vi.fn(),
      updatedAt: null,
    };
  },
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction: mocks.call }));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => () => true,
  useErpCurrency: () => 'EGP',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <main>{children}</main>,
}));
vi.mock('@erp/hooks/useScreenPref', async () => {
  const { useState } = await import('react');
  return {
    useScreenKey: () => 'follow-ups',
    useScreenPref: (_: string, initial: boolean) => useState(initial),
  };
});

import FollowUpsPage from './FollowUpsPage';

const due = {
  today: '2026-12-22',
  total: 3,
  follow_ups: [
    { kind: 'enquiry', id: 'e2', name: 'Zeina', about: 'Pie', due_on: '2026-12-25' },
    {
      kind: 'enquiry',
      id: 'e1',
      name: 'Mona',
      about: 'Cake',
      todo: 'Send prices',
      due_on: '2026-12-22',
    },
    {
      kind: 'contact',
      id: 'i1',
      customer_id: 'c1',
      name: 'Ana',
      phone: '+20 100',
      about: 'Late order',
      due_on: '2026-12-20',
    },
  ],
};

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
  mocks.data = undefined;
  mocks.error = null;
  mocks.keys = [];
});

const show = () =>
  render(
    <MemoryRouter>
      <FollowUpsPage />
    </MemoryRouter>,
  );

describe('Follow-ups', () => {
  it('puts today first, then what is late, then what is coming', () => {
    mocks.data = due;
    show();
    expect(screen.getAllByRole('list').map((l) => l.getAttribute('aria-label'))).toEqual([
      'Today',
      'Overdue',
      'Coming up',
    ]);
    const today = screen.getByRole('list', { name: 'Today' });
    expect(within(today).getByRole('link', { name: 'Mona' }).getAttribute('href')).toContain(
      '/customers/enquiry?id=e1',
    );
    const late = screen.getByRole('list', { name: 'Overdue' });
    expect(within(late).getByRole('link', { name: 'Ana' }).getAttribute('href')).toContain(
      '/customers/profile?id=c1',
    );
    expect(within(late).getByRole('link', { name: '+20 100' }).getAttribute('href')).toBe(
      'tel:+20100',
    );
  });

  it('closes a call at once and asks an enquiry for its next step', async () => {
    mocks.data = due;
    mocks.call.mockResolvedValue({ done: true });
    show();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Done: Ana' })));
    expect(mocks.call).toHaveBeenLastCalledWith('finishFollowUp', { kind: 'contact', id: 'i1' });

    fireEvent.click(screen.getByRole('button', { name: 'Done: Mona' }));
    fireEvent.change(screen.getByLabelText('Next step'), { target: { value: 'Call back' } });
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save next step' })));
    expect(screen.getByText('Choose the day of the next step.')).toBeTruthy();
    fireEvent.change(screen.getByLabelText('Do it on'), { target: { value: '2026-12-29' } });
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Save next step' })));
    expect(mocks.call).toHaveBeenLastCalledWith('finishFollowUp', {
      kind: 'enquiry',
      id: 'e1',
      next_step: 'Call back',
      next_step_on: '2026-12-29',
    });
  });

  it('asks for the week ahead and for one person when told to', () => {
    mocks.data = { ...due, follow_ups: [], total: 0 };
    show();
    expect(screen.getByText('Nobody is waiting for you')).toBeTruthy();
    fireEvent.click(screen.getByRole('switch', { name: 'Only mine' }));
    fireEvent.click(screen.getByRole('switch', { name: 'Also the next 7 days' }));
    expect(mocks.keys.at(-1)).toBe('customers:follow-ups:mine:7');
  });

  it('combines date, type and search over the loaded queue and clears all filters', () => {
    mocks.data = due;
    show();
    fireEvent.click(screen.getByRole('button', { name: 'Overdue' }));
    fireEvent.click(screen.getByRole('button', { name: 'Contacts' }));
    fireEvent.change(screen.getByRole('searchbox', { name: 'Search follow-ups' }), {
      target: { value: 'Laté 100' },
    });
    expect(screen.getByText('1 of 3 loaded')).toBeTruthy();
    expect(screen.getByText('Ana')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Enquiries' }));
    expect(screen.getByText('No matching follow-ups')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'Clear filters' }));
    expect(screen.getByText('3 of 3 loaded')).toBeTruthy();
    expect(screen.getByText('Mona')).toBeTruthy();
    expect(mocks.call).not.toHaveBeenCalled();
  });

  it('resets the upcoming filter when the week ahead is turned off', () => {
    mocks.data = due;
    show();
    const ahead = screen.getByRole('switch', { name: 'Also the next 7 days' });
    fireEvent.click(ahead);
    fireEvent.click(screen.getByRole('button', { name: 'Coming up' }));
    expect(screen.getByText('Zeina')).toBeTruthy();
    expect(screen.queryByText('Mona')).toBeNull();
    fireEvent.click(ahead);
    expect(screen.getByText('Mona')).toBeTruthy();
  });

  it('keeps contacts without a customer id readable and avoids empty profile links', () => {
    mocks.data = {
      ...due,
      follow_ups: [{ ...due.follow_ups[2], customer_id: undefined }],
      total: 1,
    };
    show();
    expect(screen.getByText('Ana')).toBeTruthy();
    expect(screen.queryByRole('link', { name: 'Ana' })).toBeNull();
  });

  it('loads additional follow-ups beyond the initial page when total exceeds shown', async () => {
    mocks.data = { ...due, total: 4 };
    mocks.call.mockResolvedValueOnce({
      today: '2026-12-22',
      total: 4,
      follow_ups: [
        {
          kind: 'contact',
          id: 'i2',
          customer_id: 'c2',
          name: 'Karim',
          about: 'Follow-up #4',
          due_on: '2026-12-19',
        },
      ],
    });
    show();
    await act(async () => fireEvent.click(screen.getByRole('button', { name: 'Load more' })));
    expect(mocks.call).toHaveBeenCalledWith(
      'listFollowUps',
      { mine: false, days: 0, offset: 3 },
      expect.any(AbortSignal),
    );
    expect(screen.getByText('Karim')).toBeTruthy();
    expect(screen.queryByRole('button', { name: 'Load more' })).toBeNull();
  });
});
