// Platform dialect lint rules, config snippets, crontab lines and iCalendar export.

import { isStar, type Parsed, type Target } from './cron-parse';

export type Lint = {
  level: 'warn' | 'error';
  message: string;
  source?: string;
  fix?: { label: string; expression: string } | undefined;
};

export const TARGETS: { id: Target; label: string }[] = [
  { id: 'unix', label: 'Unix cron' },
  { id: 'gha', label: 'GitHub Actions' },
  { id: 'vercel', label: 'Vercel' },
  { id: 'k8s', label: 'Kubernetes' },
];

const GHA_DOC =
  'https://docs.github.com/actions/reference/workflows-and-actions/events-that-trigger-workflows#schedule';
const VERCEL_DOC = 'https://vercel.com/docs/cron-jobs';
const K8S_DOC = 'https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/';
export const CRON_DOC = 'https://man7.org/linux/man-pages/man5/crontab.5.html';

function usesAliases(expr: string) {
  return /[a-z]{3}/i.test(expr.replace(/@\w+/g, ''));
}

function minGap(parsed: Parsed): number | null {
  if (parsed.kind !== 'fields') return null;
  const v = [...parsed.fields.minute.set].sort((a, b) => a - b);
  if (v.length < 2) return null;
  let g = 60 - v[v.length - 1]! + v[0]!;
  for (let i = 1; i < v.length; i++) g = Math.min(g, v[i]! - v[i - 1]!);
  return g;
}

export function lintForTarget(target: Target, parsed: Parsed, expr: string, tz: string): Lint[] {
  const out: Lint[] = [];

  if (parsed.kind === 'macro') {
    if (target === 'gha')
      out.push({
        level: 'error',
        message: `${parsed.macro} is non-standard. GitHub Actions rejects macros — use ${parsed.expanded ?? 'an explicit 5-field expression'}.`,
        source: GHA_DOC,
        fix: parsed.expanded
          ? { label: `Expand to ${parsed.expanded}`, expression: parsed.expanded }
          : undefined,
      });
    if (target === 'vercel')
      out.push({
        level: 'error',
        message: `${parsed.macro} is non-standard. Vercel rejects macros — use ${parsed.expanded ?? 'an explicit 5-field expression'}.`,
        source: VERCEL_DOC,
        fix: parsed.expanded
          ? { label: `Expand to ${parsed.expanded}`, expression: parsed.expanded }
          : undefined,
      });
  }

  if (target === 'gha') {
    const g = minGap(parsed);
    if (g !== null && g < 5)
      out.push({
        level: 'warn',
        message: `This fires every ${g} minutes. GitHub Actions' minimum interval is 5 minutes.`,
        source: GHA_DOC,
      });
    if (tz && tz !== 'UTC')
      out.push({
        level: 'warn',
        message: 'GitHub Actions always runs in UTC. It ignores CRON_TZ.',
        source: GHA_DOC,
      });
  }

  if (target === 'vercel') {
    if (usesAliases(expr))
      out.push({
        level: 'error',
        message: 'Vercel rejects day and month aliases. Use numbers — 1-5, not mon-fri.',
        source: VERCEL_DOC,
      });
    if (parsed.kind === 'fields' && !isStar(parsed.fields.dom) && !isStar(parsed.fields.dow))
      out.push({
        level: 'error',
        message:
          'Vercel forbids setting day-of-month and day-of-week together. One of them must be *.',
        source: VERCEL_DOC,
      });
    if (tz && tz !== 'UTC')
      out.push({ level: 'warn', message: 'Vercel cron always runs in UTC.', source: VERCEL_DOC });
  }

  if (target === 'k8s' && tz && tz !== 'UTC')
    out.push({
      level: 'warn',
      message: `Set timeZone: ${tz} on the CronJob — the cluster does not read your shell's TZ.`,
      source: K8S_DOC,
    });

  if (target === 'unix' && usesAliases(expr) && parsed.kind === 'fields')
    out.push({
      level: 'warn',
      message:
        'Day and month aliases parse in vixie cron but not everywhere. Use numbers for portability.',
      source: CRON_DOC,
    });

  return out;
}

export function snippetFor(target: Target, expr: string, command: string, tz: string): string {
  const zone = tz || 'UTC';
  switch (target) {
    case 'gha':
      return ['on:', '  schedule:', `    - cron: "${expr}"`].join('\n');
    case 'vercel':
      return JSON.stringify({ crons: [{ path: '/api/cron', schedule: expr }] }, null, 2);
    case 'k8s':
      return [
        'apiVersion: batch/v1',
        'kind: CronJob',
        'metadata:',
        '  name: cronform-job',
        'spec:',
        `  schedule: "${expr}"`,
        `  timeZone: "${zone}"`,
        '  jobTemplate:',
        '    spec:',
        '      template:',
        '        spec:',
        '          restartPolicy: OnFailure',
        '          containers:',
        '            - name: job',
        '              image: alpine:3',
        `              command: ["/bin/sh", "-c", ${JSON.stringify(command)}]`,
      ].join('\n');
    default:
      return zone && zone !== 'UTC' ? `CRON_TZ=${zone}\n${expr} ${command}` : `${expr} ${command}`;
  }
}

export function crontabLine(expr: string, command: string, tz: string, comment?: string) {
  const lines: string[] = [];
  // The English reading travels with the line — six months from now, the
  // comment is the difference between a crontab you trust and one you re-derive.
  if (comment) lines.push(`# ${comment}`);
  if (tz && tz !== 'UTC') lines.push(`CRON_TZ=${tz}`);
  lines.push(`${expr} ${command}`);
  return lines.join('\n');
}

/**
 * The next runs as an iCalendar file — import the schedule into any calendar.
 * Pure and deterministic (DTSTAMP derives from the first run, never the wall
 * clock), so the output is exactly testable.
 */
export function makeIcs(runs: Date[], summary: string, description: string): string {
  const stamp = (d: Date) =>
    d
      .toISOString()
      .replace(/[-:]/g, '')
      .replace(/\.\d{3}/, '');
  const esc = (s: string) =>
    s.replace(/\\/g, '\\\\').replace(/;/g, '\\;').replace(/,/g, '\\,').replace(/\n/g, '\\n');
  const dtstamp = stamp(runs[0] ?? new Date(0));
  const events = runs.map((r, i) =>
    [
      'BEGIN:VEVENT',
      `UID:cronform-${stamp(r)}-${i}@cronform`,
      `DTSTAMP:${dtstamp}`,
      `DTSTART:${stamp(r)}`,
      'DURATION:PT5M',
      `SUMMARY:${esc(summary)}`,
      `DESCRIPTION:${esc(description)}`,
      'END:VEVENT',
    ].join('\r\n'),
  );
  return [
    'BEGIN:VCALENDAR',
    'VERSION:2.0',
    'PRODID:-//cronform//EN',
    'CALSCALE:GREGORIAN',
    ...events,
    'END:VCALENDAR',
    '',
  ].join('\r\n');
}
