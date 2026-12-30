export interface OpeningHours {
  /** 0 is Sunday. */
  readonly day: number;
  readonly from: string;
  readonly to: string;
}

/** The company's booking page (`getBookingPage`, `saveBookingPage`). */
export interface BookingPageSettings {
  readonly link: string;
  readonly open: boolean;
  readonly hours: readonly OpeningHours[];
  readonly staff_ids: readonly string[];
  readonly service_ids: readonly string[];
  readonly slot_minutes: number;
  readonly notice_hours: number;
  readonly days_ahead: number;
  readonly message: string;
  readonly emails_on: boolean;
}

export type BookingPageDraft = Omit<BookingPageSettings, 'link' | 'emails_on'>;

export const WEEK: readonly { readonly day: number; readonly label: string }[] = [
  { day: 1, label: 'Monday' },
  { day: 2, label: 'Tuesday' },
  { day: 3, label: 'Wednesday' },
  { day: 4, label: 'Thursday' },
  { day: 5, label: 'Friday' },
  { day: 6, label: 'Saturday' },
  { day: 0, label: 'Sunday' },
];

export function draftOf(page: BookingPageSettings): BookingPageDraft {
  const { link: _link, emails_on: _emails, ...draft } = page;
  return draft;
}

export function bookingLink(link: string, origin: string): string {
  return link ? `${origin}/erp/book/${link}` : '';
}

/** A sensible first range for a day: another day's, else nine to five. */
export function firstHours(hours: readonly OpeningHours[], day: number): OpeningHours {
  const other = hours.find((h) => h.day !== day);
  return { day, from: other?.from ?? '09:00', to: other?.to ?? '17:00' };
}

/** What stands in the way of saving, "" when nothing does. */
export function draftProblem(draft: BookingPageDraft): string {
  if (draft.hours.length > 28) return 'Choose at most 28 opening times a week.';
  if (draft.hours.some((range) => !WEEK.some((day) => day.day === range.day)))
    return 'Choose a day of the week.';
  const clock = /^(?:[01]\d|2[0-3]):[0-5]\d$/;
  for (const { day, label } of WEEK) {
    const ranges = draft.hours
      .filter((h) => h.day === day)
      .toSorted((a, b) => a.from.localeCompare(b.from));
    for (const [i, h] of ranges.entries()) {
      if (!clock.test(h.from) || !(clock.test(h.to) || h.to === '24:00') || h.to <= h.from)
        return `${label}: the closing time must be after the opening time.`;
      const next = ranges[i + 1];
      if (next && next.from < h.to) return `${label}: two opening times overlap.`;
    }
  }
  if (!(
    Number.isInteger(draft.slot_minutes) &&
    draft.slot_minutes >= 5 &&
    draft.slot_minutes <= 240
  ))
    return 'Offer a time every 5 to 240 minutes.';
  if (!(
    Number.isInteger(draft.notice_hours) &&
    draft.notice_hours >= 0 &&
    draft.notice_hours <= 336
  ))
    return 'Ask for 0 to 336 hours of notice.';
  if (!(Number.isInteger(draft.days_ahead) && draft.days_ahead >= 1 && draft.days_ahead <= 365))
    return 'Take bookings 1 to 365 days ahead.';
  if (draft.staff_ids.length > 200 || draft.service_ids.length > 200)
    return 'Choose at most 200 employees and 200 services.';
  if (!draft.open) return '';
  if (draft.service_ids.length === 0) return 'Choose at least one service to open the page.';
  if (draft.staff_ids.length === 0) return 'Choose who takes online bookings to open the page.';
  if (draft.hours.length === 0) return 'Give your opening hours to open the page.';
  return '';
}
