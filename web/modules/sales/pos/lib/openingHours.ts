/** Opening hours on one weekday, as clock times of the company. */
export interface OpeningHours {
  /** 0 is Sunday. */
  readonly day: number;
  readonly from: string;
  /** "24:00" is the end of the day. */
  readonly to: string;
}

export const WEEK: readonly { readonly day: number; readonly label: string }[] = [
  { day: 1, label: 'Monday' },
  { day: 2, label: 'Tuesday' },
  { day: 3, label: 'Wednesday' },
  { day: 4, label: 'Thursday' },
  { day: 5, label: 'Friday' },
  { day: 6, label: 'Saturday' },
  { day: 0, label: 'Sunday' },
];

/** A sensible first range for a day: another day's, else nine to five. */
export function firstHours(hours: readonly OpeningHours[], day: number): OpeningHours {
  const other = hours.find((h) => h.day !== day);
  return { day, from: other?.from ?? '09:00', to: other?.to ?? '17:00' };
}

/** What is wrong with the hours, "" when nothing is. */
export function hoursProblem(hours: readonly OpeningHours[]): string {
  if (hours.length > 28) return 'Choose at most 28 opening times a week.';
  if (hours.some((h) => !WEEK.some((d) => d.day === h.day))) return 'Choose a day of the week.';
  for (const { day, label } of WEEK) {
    const ranges = hours
      .filter((h) => h.day === day)
      .toSorted((a, b) => a.from.localeCompare(b.from));
    for (const [i, h] of ranges.entries()) {
      const clock = /^(?:[01]\d|2[0-3]):[0-5]\d$/;
      if (!clock.test(h.from) || !(clock.test(h.to) || h.to === '24:00') || h.to <= h.from)
        return `${label}: the closing time must be after the opening time.`;
      const next = ranges[i + 1];
      if (next && next.from < h.to) return `${label}: two opening times overlap.`;
    }
  }
  return '';
}
