// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import type { BookingRequest, BookingVisit } from '@erp/platform/bookingApi';
import { BookingGuestPage } from './BookingGuestPage';
import { BookingVisitPage } from './BookingVisitPage';

/** A page that was closed lets go of what it read a tick later. */
const closed = () => new Promise((resolve) => setTimeout(resolve, 5));

const api = vi.hoisted(() => ({
  fetchBookingPage: vi.fn(),
  fetchBookingTimes: vi.fn(),
  bookVisit: vi.fn(),
  fetchBookingVisit: vi.fn(),
  fetchMoveTimes: vi.fn(),
  moveBookingVisit: vi.fn(),
  cancelBookingVisit: vi.fn(),
}));
vi.mock('@erp/platform/bookingApi', () => api);

const company = { name: 'Nile Barber', phone: '555 0100', time_zone: 'Africa/Cairo' };
const nine = '2027-03-01T09:00:00+02:00';
const ten = '2027-03-01T10:00:00+02:00';
const visit: BookingVisit = {
  company,
  service: 'Haircut',
  start: nine,
  end: '2027-03-01T09:30:00+02:00',
  status: 'booked',
  can_cancel: true,
  can_move: true,
  first_day: '2027-03-01',
  last_day: '2027-03-31',
};

const open = (path: string) =>
  render(
    <MemoryRouter initialEntries={[path]}>
      <Routes>
        <Route path="/erp/book/manage" element={<BookingVisitPage />} />
        <Route path="/erp/book/:link" element={<BookingGuestPage />} />
      </Routes>
    </MemoryRouter>,
  );

const timeButton = (iso: string) =>
  screen.findByRole('button', {
    name: new Intl.DateTimeFormat(undefined, {
      timeStyle: 'short',
      timeZone: company.time_zone,
    }).format(new Date(iso)),
  });

beforeEach(() => {
  api.fetchBookingPage.mockResolvedValue({
    company,
    currency: 'EGP',
    message: 'Ring the bell.',
    services: [{ id: 's1', name: 'Haircut', minutes: 30, price: 20 }],
    first_day: '2027-03-01',
    last_day: '2027-03-31',
  });
  api.fetchBookingTimes.mockResolvedValue([
    { date: '2027-03-01', times: [nine, ten] },
    { date: '2027-03-02', times: [] },
  ]);
  api.fetchBookingVisit.mockResolvedValue(visit);
  api.fetchMoveTimes.mockResolvedValue([{ date: '2027-03-01', times: [ten] }]);
});
afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

it('books a free time and hands over the link to change it', async () => {
  api.bookVisit.mockResolvedValue({ ...visit, token: 'secret-token', emailed: true });
  open('/erp/book/abcdefghijkl');
  fireEvent.click(await timeButton(nine));
  fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: 'Nour' } });
  fireEvent.change(screen.getByLabelText(/^Email/), { target: { value: 'nour@example.com' } });
  fireEvent.click(screen.getByRole('button', { name: 'Book this time' }));

  await screen.findByRole('heading', { name: 'You are booked' });
  expect(document.title).toBe('Book online · Nile Barber');
  const [link, body] = api.bookVisit.mock.calls[0] as [string, BookingRequest];
  expect(link).toBe('abcdefghijkl');
  expect(body).toMatchObject({ service_id: 's1', start: nine, name: 'Nour', website: '' });
  expect(body.request_id.length).toBeGreaterThanOrEqual(16);
  expect(screen.getByText(/confirmation by email/)).toBeTruthy();
  expect(
    screen.getByRole('link', { name: 'Change or cancel this booking' }).getAttribute('href'),
  ).toBe('/erp/book/manage#secret-token');
});

it('says a text message is coming when the business sends them', async () => {
  api.bookVisit.mockResolvedValue({ ...visit, token: 'secret-token', texted: true });
  open('/erp/book/abcdefghijkl');
  fireEvent.click(await timeButton(nine));
  fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: 'Nour' } });
  fireEvent.change(screen.getByLabelText(/^Email/), { target: { value: 'nour@example.com' } });
  fireEvent.click(screen.getByRole('button', { name: 'Book this time' }));
  expect(await screen.findByText(/confirmation by text message/)).toBeTruthy();
});

it('sends a retry as the same booking, and reads the times again when one was taken', async () => {
  api.bookVisit
    .mockRejectedValueOnce(new Error('The connection was lost.'))
    .mockRejectedValueOnce(Object.assign(new Error('That time was just taken.'), { status: 409 }));
  open('/erp/book/abcdefghijkl');
  fireEvent.click(await timeButton(nine));
  fireEvent.change(screen.getByLabelText(/^Name/), { target: { value: 'Nour' } });
  fireEvent.change(screen.getByLabelText(/^Email/), { target: { value: 'nour@example.com' } });
  const book = () => fireEvent.click(screen.getByRole('button', { name: 'Book this time' }));
  book();
  await screen.findByText('The connection was lost.');
  book();
  await screen.findByText('That time was just taken.');
  const ids = api.bookVisit.mock.calls.map((call) => (call[1] as BookingRequest).request_id);
  expect(ids[0]).toBe(ids[1]);
  await waitFor(() => expect(api.fetchBookingTimes).toHaveBeenCalledTimes(2));
  expect(screen.queryByRole('button', { name: 'Book this time' })).toBeNull();
});

it('says so when the page is not available or has no free time', async () => {
  api.fetchBookingTimes.mockResolvedValue([]);
  open('/erp/book/abcdefghijkl');
  await screen.findByText(/No free times in these days/);
  cleanup();
  await closed();
  api.fetchBookingPage.mockRejectedValue(new Error('This booking page is not available.'));
  open('/erp/book/abcdefghijkl');
  await screen.findByText('This booking page is not available.');
});

it('moves and cancels a booking from its own link', async () => {
  api.moveBookingVisit.mockResolvedValue({ ...visit, start: ten });
  api.cancelBookingVisit.mockResolvedValue({
    ...visit,
    status: 'cancelled',
    can_cancel: false,
    can_move: false,
  });
  open('/erp/book/manage#secret-token');
  fireEvent.click(await screen.findByRole('button', { name: 'Change the time' }));
  fireEvent.click(await timeButton(ten));
  fireEvent.click(screen.getByRole('button', { name: /^Move to/ }));
  await screen.findByText('The time was changed.');
  expect(api.fetchBookingVisit.mock.calls[0]?.[0]).toBe('secret-token');
  expect(api.moveBookingVisit).toHaveBeenCalledWith('secret-token', ten);

  fireEvent.click(screen.getByRole('button', { name: 'Cancel the booking' }));
  await screen.findByRole('heading', { name: 'Cancel this booking?' });
  const confirm = screen.getAllByRole('button', { name: 'Cancel the booking' }).at(-1);
  if (confirm) fireEvent.click(confirm);
  await waitFor(() => expect(api.cancelBookingVisit).toHaveBeenCalledWith('secret-token'));
  await screen.findByText('Cancelled');
  expect(screen.queryByRole('button', { name: 'Change the time' })).toBeNull();
});
