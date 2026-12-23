import { ArchiveIcon, BanIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { Timestamp } from './Timestamp';

export type RecordInactiveKind = 'archived' | 'voided' | 'cancelled' | 'inactive';

export interface RecordInactiveState {
  readonly kind: RecordInactiveKind;
  readonly label: string;
  readonly tone: 'warn' | 'bad';
  readonly reason?: string | undefined;
  readonly at?: string | undefined;
}

const VOID_STATUSES = new Set(['void', 'voided', 'reversed']);
const CANCEL_STATUSES = new Set(['cancelled', 'canceled', 'rejected', 'terminated']);
const ARCHIVE_STATUSES = new Set(['archived', 'discontinued', 'retired']);

function textOf(value: unknown): string | undefined {
  return typeof value === 'string' && value.trim() ? value.trim() : undefined;
}

/**
 * Inspects a generic ERP record for archived, soft-deleted, voided, cancelled,
 * or deactivated state so record sheets and cards surface a clear visual ribbon.
 */
export function getRecordInactiveState(
  record: ErpRecord | null | undefined,
  statusField: string = 'status',
): RecordInactiveState | null {
  if (!record) return null;
  const reason =
    textOf(record['archive_reason']) ??
    textOf(record['void_reason']) ??
    textOf(record['cancellation_reason']);
  const at =
    textOf(record['archived_at']) ??
    textOf(record['deleted_at']) ??
    textOf(record['voided_at']) ??
    textOf(record['cancelled_at']);

  if (record['archived'] === true || textOf(record['deleted_at'])) {
    return { kind: 'archived', label: 'Archived', tone: 'warn', reason, at };
  }
  const status = textOf(record[statusField])?.toLowerCase();
  if (status && VOID_STATUSES.has(status)) {
    return { kind: 'voided', label: 'Voided', tone: 'bad', reason, at };
  }
  if (status && CANCEL_STATUSES.has(status)) {
    return {
      kind: 'cancelled',
      label: status === 'rejected' ? 'Rejected' : 'Cancelled',
      tone: 'bad',
      reason,
      at,
    };
  }
  if (status && ARCHIVE_STATUSES.has(status)) {
    return { kind: 'archived', label: 'Archived', tone: 'warn', reason, at };
  }
  if (record['is_active'] === false) {
    return { kind: 'inactive', label: 'Inactive', tone: 'warn', reason, at };
  }
  return null;
}

/** Compact inline badge for archived, voided, cancelled, or inactive rows/cards. */
export function ArchivedBadge({
  state,
  className,
}: {
  readonly state: RecordInactiveState;
  readonly className?: string | undefined;
}) {
  const Icon = state.tone === 'bad' ? BanIcon : ArchiveIcon;
  return (
    <span
      className={cn(
        chromeText.xs,
        'inline-flex items-center gap-1 rounded-md border px-2 py-0.5 font-semibold tracking-wide uppercase',
        state.tone === 'bad'
          ? 'border-bad/35 bg-badbg text-bad'
          : 'border-warn/35 bg-warnbg text-warn',
        className,
      )}
    >
      <Icon aria-hidden="true" className="size-3 shrink-0" />
      <span>{state.label}</span>
    </span>
  );
}

/**
 * Visual state ribbon banner shown at the top of archived, voided, cancelled,
 * or deactivated record detail sheets (ported from archived linear-erp).
 */
export function ArchivedRibbon({
  record,
  statusField = 'status',
  className,
}: {
  readonly record: ErpRecord | null | undefined;
  readonly statusField?: string | undefined;
  readonly className?: string | undefined;
}) {
  const state = getRecordInactiveState(record, statusField);
  if (!state) return null;
  const Icon = state.tone === 'bad' ? BanIcon : ArchiveIcon;
  return (
    <div
      role="status"
      data-record-state={state.kind}
      className={cn(
        'erp-ribbon mb-2.5 flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border px-3 py-2',
        state.tone === 'bad'
          ? 'border-bad/35 bg-badbg/90 text-bad'
          : 'border-warn/35 bg-warnbg/90 text-warn',
        className,
      )}
    >
      <div className="flex min-w-0 items-center gap-2">
        <Icon aria-hidden="true" className="size-4 shrink-0" />
        <div className="min-w-0">
          <p className={cn(chromeText.xs, 'font-bold tracking-wider uppercase')}>{state.label}</p>
          {state.reason && (
            <p className={cn(chromeText.xs, 'mt-0.5 break-words text-ink2')}>{state.reason}</p>
          )}
        </div>
      </div>
      {state.at && (
        <span className={cn(chromeText.xs, 'shrink-0 text-ink2 tabular-nums')}>
          <Timestamp value={state.at} show="date" />
        </span>
      )}
    </div>
  );
}
