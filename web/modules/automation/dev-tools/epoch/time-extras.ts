const DAY_MS = 86400000;

export function extraFormats(moment: number) {
  const seconds = Math.floor(moment / 1000);
  const iso = new Date(moment).toISOString();
  return [
    { label: 'RFC 3339', value: `${iso.slice(0, -1).replace(/\.000$/, '')}+00:00` },
    { label: 'Discord tag', value: `<t:${seconds}:R>` },
    { label: 'Excel serial', value: (moment / DAY_MS + 25569).toFixed(6) },
    { label: 'Julian day', value: (moment / DAY_MS + 2440587.5).toFixed(5) },
    {
      label: '.NET ticks',
      value: (BigInt(moment) * BigInt(10000) + BigInt('621355968000000000')).toString(),
    },
    {
      label: 'Hex seconds',
      value: `${seconds < 0 ? '-' : ''}0x${Math.abs(seconds).toString(16).toUpperCase()}`,
    },
  ];
}

const WORD_UNITS: Array<[RegExp, number]> = [
  [/^mo(nths?)?$/, 2629800000],
  [/^y((ea)?rs?)?$/, 31557600000],
  [/^s(ec(ond)?s?)?$/, 1000],
  [/^m(in(ute)?s?)?$/, 60000],
  [/^h((ou)?rs?)?$/, 3600000],
  [/^d(ays?)?$/, DAY_MS],
  [/^w((ee)?ks?)?$/, 7 * DAY_MS],
];

const WEEKDAYS = ['sun', 'mon', 'tue', 'wed', 'thu', 'fri', 'sat'];

// Parses "smart jump" phrases: "+2h", "-90m", "tomorrow 9am", "noon",
// "next fri", a bare epoch, or anything Date.parse understands.
export function parseNaturalJump(input: string, base: number): number | null {
  const text = input.trim().toLowerCase();
  if (!text) return null;
  if (text === 'now') return Date.now();

  if (/^-?\d{10,13}$/.test(text)) {
    const numeric = Number(text);
    return text.replace('-', '').length <= 11 ? numeric * 1000 : numeric;
  }

  const relative = text.match(/^([+-])\s*(\d+(?:\.\d+)?)\s*([a-z]+)$/);
  if (relative) {
    const unit = WORD_UNITS.find(([pattern]) => pattern.test(relative[3] ?? ''));
    if (!unit) return null;
    const sign = relative[1] === '-' ? -1 : 1;
    return Math.round(base + sign * Number(relative[2]) * unit[1]);
  }

  const dayWord = text.match(
    /^(today|tomorrow|yesterday|midnight|noon)(?:\s+(\d{1,2})(?::(\d{2}))?\s*(am|pm)?)?$/,
  );
  if (dayWord) {
    const date = new Date(base);
    if (dayWord[1] === 'tomorrow') date.setDate(date.getDate() + 1);
    if (dayWord[1] === 'yesterday') date.setDate(date.getDate() - 1);
    let hours = dayWord[1] === 'noon' ? 12 : 0;
    let minutes = 0;
    if (dayWord[2]) {
      hours = Number(dayWord[2]);
      minutes = Number(dayWord[3] ?? 0);
      if (dayWord[4]) hours = (hours % 12) + (dayWord[4] === 'pm' ? 12 : 0);
      if (hours > 23 || minutes > 59) return null;
    }
    date.setHours(hours, minutes, 0, 0);
    return date.getTime();
  }

  const weekday = text.match(/^(?:next\s+)?(sun|mon|tue|wed|thu|fri|sat)[a-z]*$/);
  if (weekday) {
    const target = WEEKDAYS.indexOf(weekday[1] ?? '');
    const date = new Date(base);
    date.setDate(date.getDate() + ((target - date.getDay() + 7) % 7 || 7));
    return date.getTime();
  }

  const parsed = Date.parse(input);
  return Number.isNaN(parsed) ? null : parsed;
}

function zoneOffsetMinutes(moment: number, timeZone: string) {
  const part =
    new Intl.DateTimeFormat('en-US', { timeZone, timeZoneName: 'longOffset' })
      .formatToParts(new Date(moment))
      .find((entry) => entry.type === 'timeZoneName')?.value ?? 'GMT';
  const match = part.match(/GMT([+-])(\d{1,2})(?::(\d{2}))?/);
  if (!match) return 0;
  return (match[1] === '-' ? -1 : 1) * (Number(match[2]) * 60 + Number(match[3] ?? 0));
}

export function isDST(moment: number, timeZone: string) {
  try {
    const year = new Date(moment).getUTCFullYear();
    const january = zoneOffsetMinutes(Date.UTC(year, 0, 1), timeZone);
    const july = zoneOffsetMinutes(Date.UTC(year, 6, 1), timeZone);
    if (january === july) return false;
    return zoneOffsetMinutes(moment, timeZone) === Math.max(january, july);
  } catch {
    return false;
  }
}

export function isValidZone(timeZone: string) {
  try {
    new Intl.DateTimeFormat('en-US', { timeZone });
    return true;
  } catch {
    return false;
  }
}

export function listTimeZones(): string[] {
  const intl = Intl as typeof Intl & { supportedValuesOf?: (key: string) => string[] };
  try {
    return intl.supportedValuesOf?.('timeZone') ?? [];
  } catch {
    return [];
  }
}

export function zoneCity(timeZone: string) {
  return timeZone.split('/').pop()?.replace(/_/g, ' ') ?? timeZone;
}

function icsStamp(moment: number) {
  return new Date(moment)
    .toISOString()
    .replace(/[-:]/g, '')
    .replace(/\.\d{3}/, '');
}

export function icsForMoment(moment: number) {
  const seconds = Math.floor(moment / 1000);
  return [
    'BEGIN:VCALENDAR',
    'VERSION:2.0',
    'PRODID:-//epocTime//EN',
    'BEGIN:VEVENT',
    `UID:epoctime-${seconds}@epoctime`,
    `DTSTAMP:${icsStamp(Date.now())}`,
    `DTSTART:${icsStamp(moment)}`,
    `DTEND:${icsStamp(moment + 3600000)}`,
    'SUMMARY:epocTime moment',
    `DESCRIPTION:Unix ${seconds} — ${new Date(moment).toISOString()}`,
    'END:VEVENT',
    'END:VCALENDAR',
  ].join('\r\n');
}
