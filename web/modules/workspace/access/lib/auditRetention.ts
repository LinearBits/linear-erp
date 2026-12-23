import { callErpFunction } from '@erp-platform/api/client';
import { formatCount } from '@erp/kit/format';

/** How long the workspace keeps its audit log (`getTenantWorkspacePolicies`). */
export interface AuditRetention {
  readonly days: number;
  /** The workspace follows the standard period instead of one it chose. */
  readonly standard: boolean;
  readonly standardDays: number;
  readonly minDays: number;
}

/** Sent to follow the standard period again. */
export const STANDARD_PERIOD = 0;

const YEARS = [1, 2, 3, 5, 7, 10] as const;

/** Rounded up, so a chosen year never ends a day early because of a leap day. */
const yearsInDays = (years: number) => Math.ceil(years * 365.25);

function days(value: unknown): number {
  const n = Number(value);
  return Number.isInteger(n) && n > 0 ? n : 0;
}

function readRetention(row: Readonly<Record<string, unknown>> | null): AuditRetention {
  const kept = days(row?.['audit_retention_days']);
  if (!kept) throw new Error('The server did not say how long the audit log is kept.');
  return {
    days: kept,
    standard: row?.['audit_retention_is_standard'] === true,
    standardDays: days(row?.['audit_retention_standard_days']) || kept,
    minDays: days(row?.['audit_retention_min_days']),
  };
}

export async function getAuditRetention(signal: AbortSignal): Promise<AuditRetention> {
  return readRetention(
    await callErpFunction<Record<string, unknown> | null>('getTenantWorkspacePolicies', {}, signal),
  );
}

/** `STANDARD_PERIOD` or a number of days at or above the server's shortest. */
export async function saveAuditRetention(period: number): Promise<AuditRetention> {
  return readRetention(
    await callErpFunction<Record<string, unknown> | null>('updateTenantWorkspacePolicies', {
      audit_retention_days: period,
    }),
  );
}

/** "7 years", or "400 days" for a period that is no whole number of years. */
export function periodLabel(period: number): string {
  const years = Math.floor(period / 365);
  if (years > 0 && period >= years * 365 && period <= yearsInDays(years)) {
    return years === 1 ? '1 year' : `${years} years`;
  }
  return `${formatCount(period)} days`;
}

export interface PeriodChoice {
  readonly value: number;
  readonly label: string;
}

/** The standard period first, then whole years, then the workspace's own if it is neither. */
export function periodChoices(saved: AuditRetention): readonly PeriodChoice[] {
  const years = YEARS.map((n) => ({ value: yearsInDays(n), label: periodLabel(yearsInDays(n)) }));
  const own =
    saved.standard || years.some((y) => y.value === saved.days)
      ? []
      : [{ value: saved.days, label: periodLabel(saved.days) }];
  return [
    { value: STANDARD_PERIOD, label: `Standard (${periodLabel(saved.standardDays)})` },
    ...[...years, ...own].filter((c) => c.value >= saved.minDays).sort((a, b) => a.value - b.value),
  ];
}
