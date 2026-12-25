import { callPublicPage } from './publicPageApi';

/* The public booking page (`/api/v1/public/booking-pages/:link`) and one
 * customer's booking (`/api/v1/public/booking-visits/*`, by the token in their
 * own link, which travels in the body only). */

export interface BookingCompany {
  readonly name: string;
  readonly phone?: string;
  readonly email?: string;
  readonly address?: string;
  readonly time_zone: string;
}

export interface BookingServiceOffer {
  readonly id: string;
  readonly name: string;
  readonly description?: string;
  readonly minutes: number;
  readonly price?: number;
}

export interface PublicBookingPage {
  readonly company: BookingCompany;
  readonly currency?: string;
  readonly message?: string;
  readonly services: readonly BookingServiceOffer[];
  readonly first_day: string;
  readonly last_day: string;
}

export interface BookingDay {
  readonly date: string;
  readonly times: readonly string[];
}

export interface BookingVisit {
  readonly company: BookingCompany;
  readonly service: string;
  readonly start: string;
  readonly end: string;
  readonly status: 'booked' | 'cancelled' | 'done';
  readonly can_cancel: boolean;
  readonly can_move: boolean;
  readonly why?: string;
  readonly first_day?: string;
  readonly last_day?: string;
  readonly token?: string;
  readonly emailed?: boolean;
  readonly texted?: boolean;
}

export interface BookingRequest {
  readonly service_id: string;
  readonly start: string;
  readonly name: string;
  readonly email: string;
  readonly phone: string;
  readonly notes: string;
  readonly request_id: string;
  readonly website: string;
}

const page = (link: string) => `booking-pages/${encodeURIComponent(link)}`;

export const fetchBookingPage = (link: string, signal?: AbortSignal) =>
  callPublicPage<PublicBookingPage>(page(link), { signal });

export const fetchBookingTimes = (
  link: string,
  service: string,
  from: string,
  days: number,
  signal?: AbortSignal,
) =>
  callPublicPage<readonly BookingDay[]>(
    `${page(link)}/times?${new URLSearchParams({ service_id: service, from, days: String(days) })}`,
    { signal },
  );

export const bookVisit = (link: string, body: BookingRequest) =>
  callPublicPage<BookingVisit>(page(link), { body });

export const fetchBookingVisit = (token: string, signal?: AbortSignal) =>
  callPublicPage<BookingVisit>('booking-visits/view', { body: { token }, signal });

export const fetchMoveTimes = (token: string, from: string, days: number, signal?: AbortSignal) =>
  callPublicPage<readonly BookingDay[]>('booking-visits/times', {
    body: { token, from, days },
    signal,
  });

export const moveBookingVisit = (token: string, start: string) =>
  callPublicPage<BookingVisit>('booking-visits/move', { body: { token, start } });

export const cancelBookingVisit = (token: string) =>
  callPublicPage<BookingVisit>('booking-visits/cancel', { body: { token } });
