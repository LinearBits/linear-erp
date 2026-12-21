import { useEffect } from 'react';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { erpModulePath } from '@erp/erpPaths';
import { useErpBootstrap, useErpCan, useErpSession } from '@erp/hooks/useErpSession';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { countOf } from '@erp/kit/format';
import { ERP_MENU } from './moduleMenu';
import { savedScreenAvailable } from './screens';

/** A till request runs out after this long; the server refuses to decide an older one. */
const TILL_REQUEST_MS = 10 * 60_000;
/** Somebody stands at the counter while a till request waits. */
const TILL_POLL_MS = 20_000;
const LEAVE_POLL_MS = 5 * 60_000;
const PAGE = 50;

export interface WaitingApprovals {
  readonly id: 'till' | 'leave';
  readonly count: number;
  readonly href: string;
  /** "2 till requests". */
  readonly label: string;
}

/** Till requests still open at `now`; one nobody answered in time is not waiting any more. */
export function openTillRequests(
  rows: readonly Readonly<Record<string, unknown>>[],
  now: number,
): number {
  return rows.filter((row) => {
    const at = Date.parse(String(row['created_at'] ?? ''));
    return Number.isNaN(at) || now - at <= TILL_REQUEST_MS;
  }).length;
}

/** The requests in a `getLeaveReviewDetails` answer that are the viewer's to decide. */
export function decidableLeave(payload: unknown): number {
  if (!Array.isArray(payload)) return 0;
  return payload.filter((row: { decision?: unknown } | null) =>
    ['direct', 'workflow'].includes(String(row?.decision)),
  ).length;
}

async function countTillRequests(signal: AbortSignal): Promise<number> {
  const page = await listEntities('ApprovalWorkflow', {
    size: PAGE,
    sort: '-created_at',
    filter: { entity_type: 'POSApproval', status: 'pending' },
    fields: ['id', 'created_at'],
    signal,
  });
  return openTillRequests(page.items, Date.now());
}

async function countLeave(signal: AbortSignal): Promise<number> {
  const page = await listEntities('LeaveRequest', {
    size: PAGE,
    filter: { status: 'pending' },
    fields: ['id'],
    signal,
  });
  const ids = page.items.map((row) => row.id);
  if (!ids.length) return 0;
  return decidableLeave(await callErpFunction<unknown>('getLeaveReviewDetails', { ids }, signal));
}

function useCount(
  key: string | null,
  load: (signal: AbortSignal) => Promise<number>,
  every: number | null,
): number {
  const { data, reload } = useErpResource(key, load);
  useEffect(() => {
    if (!key || every === null) return undefined;
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') reload();
    }, every);
    return () => window.clearInterval(timer);
  }, [key, every, reload]);
  return key ? (data ?? 0) : 0;
}

/** Whether the viewer can open one of the ERP's own screens in this workspace. */
export function useScreenOpen(): (moduleId: string, page: string) => boolean {
  const session = useErpSession();
  const can = useErpCan();
  const enabled = useErpBootstrap().data?.enabledModules;
  const { canViewModule, canViewPage } = useErpViewerAccess();
  return (moduleId, page) => {
    const module = ERP_MENU.find((m) => m.id === moduleId);
    return Boolean(
      session.status === 'ready' &&
      module &&
      canViewModule(module) &&
      savedScreenAvailable(module, erpModulePath(moduleId, page), can, enabled, canViewPage),
    );
  };
}

/**
 * What waits for this person's decision, the till first. `poll` keeps it
 * current; the header does that once for every other reader.
 */
export function useWaitingApprovals({ poll = false } = {}): readonly WaitingApprovals[] {
  const open = useScreenOpen();
  const till = useCount(
    open('pos', 'approvals') ? 'entity:ApprovalWorkflow:waiting-at-till' : null,
    countTillRequests,
    poll ? TILL_POLL_MS : null,
  );
  const leave = useCount(
    open('hr', 'approvals') ? 'entity:LeaveRequest:waiting-for-me' : null,
    countLeave,
    poll ? LEAVE_POLL_MS : null,
  );
  const all: readonly WaitingApprovals[] = [
    {
      id: 'till',
      count: till,
      href: erpModulePath('pos', 'approvals'),
      label: countOf(till, 'till request'),
    },
    {
      id: 'leave',
      count: leave,
      href: erpModulePath('hr', 'approvals'),
      label: countOf(leave, 'leave request'),
    },
  ];
  return all.filter((entry) => entry.count > 0);
}
