import { formatCount } from '@erp/kit/format';
import type { CodeLanguage } from '../shared/code-languages';

export type EpochUnit = 'seconds' | 'milliseconds';

export function toEpochText(moment: number, unit: EpochUnit) {
  return String(unit === 'seconds' ? Math.floor(moment / 1000) : Math.floor(moment));
}

export function toLocalInput(moment: number) {
  const date = new Date(moment);
  const local = new Date(moment - date.getTimezoneOffset() * 60000);
  if (
    !Number.isFinite(local.getTime()) ||
    local.getUTCFullYear() < 1 ||
    local.getUTCFullYear() > 9999
  )
    return '';
  return local.toISOString().slice(0, 23);
}

export function parseEpoch(value: string, unit: EpochUnit) {
  const normalized = value.trim();
  if (!/^-?\d+$/.test(normalized)) return null;
  const numeric = Number(normalized);
  const moment = unit === 'seconds' ? numeric * 1000 : numeric;
  return Number.isFinite(moment) && !Number.isNaN(new Date(moment).getTime()) ? moment : null;
}

export function formatLongDate(moment: number, timeZone: string) {
  return new Intl.DateTimeFormat('en-US', {
    timeZone,
    weekday: 'long',
    month: 'long',
    day: 'numeric',
    year: 'numeric',
  }).format(new Date(moment));
}

export function formatClock(moment: number, timeZone: string, includeSeconds = true) {
  return new Intl.DateTimeFormat('en-US', {
    timeZone,
    hour: '2-digit',
    minute: '2-digit',
    second: includeSeconds ? '2-digit' : undefined,
    hourCycle: 'h23',
  }).format(new Date(moment));
}

export function formatZoneName(moment: number, timeZone: string) {
  const part = new Intl.DateTimeFormat('en-US', {
    timeZone,
    timeZoneName: 'shortOffset',
  })
    .formatToParts(new Date(moment))
    .find((entry) => entry.type === 'timeZoneName');
  const offset = part?.value;
  if (offset === 'GMT' || offset === 'GMT+0' || offset === 'GMT-0') return 'UTC+0';
  return offset?.replace('GMT', 'UTC') ?? timeZone;
}

export function formatRelative(moment: number, now: number) {
  const difference = moment - now;
  const absolute = Math.abs(difference);
  const units: Array<[Intl.RelativeTimeFormatUnit, number]> = [
    ['year', 31557600000],
    ['month', 2629800000],
    ['day', 86400000],
    ['hour', 3600000],
    ['minute', 60000],
    ['second', 1000],
  ];
  const [unit, size] = units.find(([, amount]) => absolute >= amount) ?? units.at(-1)!;
  return new Intl.RelativeTimeFormat('en', { numeric: 'auto' }).format(
    Math.round(difference / size),
    unit,
  );
}

export function formatDuration(moment: number, now: number) {
  const seconds = Math.round(Math.abs(moment - now) / 1000);
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${formatCount(days)}d ${hours}h ${minutes}m`;
  if (hours > 0) return `${hours}h ${minutes}m`;
  return `${minutes}m ${seconds % 60}s`;
}

export function getCalendarStats(moment: number, timeZone: string) {
  const parts = new Intl.DateTimeFormat('en-US-u-ca-gregory', {
    timeZone,
    year: 'numeric',
    month: 'numeric',
    day: 'numeric',
  }).formatToParts(new Date(moment));
  const value = (type: string) => Number(parts.find((part) => part.type === type)?.value);
  const year = value('year');
  const month = value('month');
  const day = value('day');
  const date = new Date(Date.UTC(year, month - 1, day));
  const dayOfYear = Math.floor((date.getTime() - Date.UTC(year, 0, 0)) / 86400000);
  const thursday = new Date(date);
  thursday.setUTCDate(date.getUTCDate() + 3 - ((date.getUTCDay() + 6) % 7));
  const firstThursday = new Date(Date.UTC(thursday.getUTCFullYear(), 0, 4));
  firstThursday.setUTCDate(firstThursday.getUTCDate() + 3 - ((firstThursday.getUTCDay() + 6) % 7));
  const week = 1 + Math.round((thursday.getTime() - firstThursday.getTime()) / 604800000);
  const leap = year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);
  return {
    week,
    dayOfYear,
    quarter: Math.ceil(month / 3),
    yearProgress: Math.round((dayOfYear / (leap ? 366 : 365)) * 100),
  };
}

export function codeFor(language: CodeLanguage, moment: number) {
  const seconds = Math.floor(moment / 1000);
  const iso = new Date(moment).toISOString();
  if (language === 'Python') {
    return `from datetime import datetime, timezone\n\nepoch = ${seconds}\nmoment = datetime.fromtimestamp(epoch, tz=timezone.utc)\nprint(moment.isoformat())  # ${iso}`;
  }
  if (language === 'Go') {
    return `epoch := int64(${seconds})\nmoment := time.Unix(epoch, 0).UTC()\nfmt.Println(moment.Format(time.RFC3339))\n// ${iso}`;
  }
  if (language === 'Rust') {
    return `let epoch = ${seconds};\nlet moment = DateTime::from_timestamp(epoch, 0).unwrap();\nprintln!("{}", moment.to_rfc3339());\n// ${iso}`;
  }
  if (language === 'PHP') {
    return `$epoch = ${seconds};\n$moment = new DateTimeImmutable("@$epoch");\necho $moment->format(DATE_ATOM);\n// ${iso}`;
  }
  if (language === 'Java') {
    return `long epoch = ${seconds}L;\nInstant moment = Instant.ofEpochSecond(epoch);\nSystem.out.println(moment);\n// ${iso}`;
  }
  if (language === 'C#') {
    return `var epoch = ${seconds}L;\nvar moment = DateTimeOffset.FromUnixTimeSeconds(epoch);\nConsole.WriteLine(moment.ToString("o"));\n// ${iso}`;
  }
  if (language === 'SQL') {
    return `-- PostgreSQL\nSELECT TO_TIMESTAMP(${seconds}) AT TIME ZONE 'UTC';\n-- MySQL\nSELECT FROM_UNIXTIME(${seconds});\n-- ${iso}`;
  }
  return `const epoch = ${seconds};\nconst moment = new Date(epoch * 1000);\nconsole.log(moment.toISOString());\n// ${iso}`;
}
