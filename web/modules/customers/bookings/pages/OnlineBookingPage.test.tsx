// @vitest-environment happy-dom
import type { ReactNode } from 'react';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import OnlineBookingPage from './OnlineBookingPage';

const call = vi.hoisted(() => vi.fn());
const state = vi.hoisted(() => ({ can: (_: string) => true, page: {} as Record<string, unknown> }));

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: call, listEntities: vi.fn() }));
vi.mock('@erp-platform/api/useErpResource', () => ({
  useErpResource: (key: string | null) => ({
    data: !key
      ? undefined
      : key.startsWith('fn:getBookingPage')
        ? state.page
        : key.startsWith('entity:BookingService')
          ? { items: [{ id: 's1', name: 'Haircut', duration_minutes: 30, price: 0 }] }
          : {
              items: [
                { id: 'e1', full_name: 'Sara' },
                { id: 'e2', full_name: 'Gone', employment_status: 'terminated' },
              ],
            },
    loading: false,
    error: null,
    reload: vi.fn(),
  }),
}));
vi.mock('@erp/hooks/useErpSession', () => ({
  useErpCan: () => state.can,
  useErpCurrency: () => 'USD',
}));
vi.mock('@erp/components/ErpPage', () => ({
  ErpPage: ({ children }: { children: ReactNode }) => <div>{children}</div>,
}));

const closed = {
  link: '',
  open: false,
  hours: [],
  staff_ids: [],
  service_ids: [],
  slot_minutes: 30,
  notice_hours: 2,
  days_ahead: 30,
  message: '',
  emails_on: false,
};
const show = () =>
  render(
    <MemoryRouter>
      <OnlineBookingPage />
    </MemoryRouter>,
  );

beforeEach(() => {
  state.can = () => true;
  state.page = closed;
  call.mockResolvedValue({});
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it('opens the page once it has services, staff and hours', async () => {
  show();
  expect(screen.getByText('The page gets its link when you save it.')).toBeTruthy();
  expect(screen.queryByText('Gone')).toBeNull();
  fireEvent.click(screen.getByLabelText(/Take bookings online/));
  expect(screen.getByText('Customers get no confirmation by email')).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'Save' }));
  await screen.findByText('Choose at least one service to open the page.');
  expect(call).not.toHaveBeenCalled();

  fireEvent.click(screen.getByLabelText(/Haircut/));
  fireEvent.click(screen.getByLabelText('Sara'));
  fireEvent.click(screen.getByLabelText('Monday'));
  fireEvent.click(screen.getByRole('button', { name: 'Save' }));
  await waitFor(() =>
    expect(call).toHaveBeenCalledWith(
      'saveBookingPage',
      expect.objectContaining({
        open: true,
        service_ids: ['s1'],
        staff_ids: ['e1'],
        hours: [{ day: 1, from: '09:00', to: '17:00' }],
      }),
    ),
  );
});

it('makes a new link only after a second thought', async () => {
  state.page = { ...closed, link: 'abcdefghijkl' };
  show();
  expect(screen.getByText(/\/erp\/book\/abcdefghijkl$/)).toBeTruthy();
  fireEvent.click(screen.getByRole('button', { name: 'New link' }));
  expect(call).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole('button', { name: 'Make a new link' }));
  await waitFor(() => expect(call).toHaveBeenCalledWith('replaceBookingPageLink', {}));
});

it('is read only for somebody who may not edit services', () => {
  state.can = (permission) => !permission.endsWith(':edit');
  state.page = { ...closed, link: 'abcdefghijkl' };
  show();
  expect(screen.queryByRole('button', { name: 'Save' })).toBeNull();
  expect(screen.queryByRole('button', { name: 'New link' })).toBeNull();
  expect(screen.getByLabelText(/Take bookings online/)).toHaveProperty('disabled', true);
});
