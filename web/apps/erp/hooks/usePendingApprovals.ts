import { useMemo, useState } from 'react';
import {
  actionsAwaitApproval,
  PENDING_APPROVAL_CHECKING,
  PENDING_APPROVAL_FIELD,
  type PendingApproval,
} from '@erp/kit/actionRules';
import type { ErpEntitySurface, ErpRecord } from '@erp/kit/entity';
import {
  approvalRecordTypes,
  PENDING_APPROVALS_BATCH,
  readPendingApprovals,
  withPendingApproval,
} from '@erp/kit/pendingApprovals';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

type Approvals = ReadonlyMap<string, PendingApproval>;

/**
 * Which of `ids` wait for an approval request of any of `recordTypes`, one
 * call per type and hundred records, made together.
 */
export async function loadPendingApprovals(
  recordTypes: string | readonly string[],
  ids: readonly string[],
  signal: AbortSignal,
): Promise<Approvals> {
  const batches: (readonly string[])[] = [];
  for (let i = 0; i < ids.length; i += PENDING_APPROVALS_BATCH)
    batches.push(ids.slice(i, i + PENDING_APPROVALS_BATCH));
  const types = typeof recordTypes === 'string' ? [recordTypes] : recordTypes;
  const answers = await Promise.all(
    types.flatMap((recordType) =>
      batches.map((batch) =>
        callErpFunction<unknown>(
          'getPendingApprovals',
          { record_type: recordType, record_ids: batch },
          signal,
        ),
      ),
    ),
  );
  // In the order asked, so a record two types name keeps the later one's request.
  return new Map(answers.flatMap((payload) => [...readPendingApprovals(payload)]));
}

const idsOf = (records: readonly (ErpRecord | null)[]) =>
  [
    ...new Set(
      records.flatMap((record) => (record && typeof record.id === 'string' ? [record.id] : [])),
    ),
  ].sort();

/**
 * `record` marked with its request, or as still being checked when a read is
 * under way and no answer yet covers it.
 */
const markOne = (
  record: ErpRecord,
  approvals: Approvals | undefined,
  unanswered: ((id: string) => boolean) | null,
): ErpRecord => {
  const out = withPendingApproval(record, approvals);
  if (out !== record || !unanswered || typeof record.id !== 'string' || !unanswered(record.id))
    return out;
  return { ...record, [PENDING_APPROVAL_FIELD]: PENDING_APPROVAL_CHECKING };
};

const marked = (
  records: readonly ErpRecord[],
  approvals: Approvals | undefined,
  unanswered: ((id: string) => boolean) | null,
) =>
  approvals?.size || unanswered
    ? records.map((record) => markOne(record, approvals, unanswered))
    : records;

/**
 * The rows of an entity list and its open record, each marked with the
 * approval request it waits for: one read per page, made only when one of the
 * surface's actions waits for it (`notAwaitingApproval`). While a new page is
 * read, the last answer still marks the records it named.
 */
export function usePendingApprovalRows(
  surface: ErpEntitySurface,
  rows: readonly ErpRecord[],
  boardRows: readonly ErpRecord[],
  openRecord: ErpRecord | null,
) {
  const recordTypes = useMemo(
    () => (actionsAwaitApproval(surface.actions ?? []) ? approvalRecordTypes(surface.entity) : []),
    [surface.actions, surface.entity],
  );
  const recordType = recordTypes.join('+');
  const openId = typeof openRecord?.id === 'string' ? openRecord.id : null;
  const ids = useMemo(
    () => (recordType ? idsOf([...rows, ...boardRows, openId ? { id: openId } : null]) : []),
    [recordType, rows, boardRows, openId],
  );
  const pending = useErpResource(
    recordType && ids.length
      ? `entity:${surface.entity}:pending-approvals:${recordType}:${ids.join(',')}`
      : null,
    (signal) => loadPendingApprovals(recordTypes, ids, signal),
  );
  const [last, setLast] = useState<
    { readonly approvals: Approvals; readonly ids: ReadonlySet<string> } | undefined
  >(undefined);
  if (pending.data && pending.data !== last?.approvals)
    setLast({ approvals: pending.data, ids: new Set(ids) });
  const approvals = pending.data ?? last?.approvals;
  // While this page's read is under way (and has not failed: then the server
  // still refuses), records the last answer did not cover wait for it.
  const checking = Boolean(recordType && ids.length && !pending.data && !pending.error);
  const lastIds = last?.ids;
  const unanswered = useMemo(
    () => (checking ? (id: string) => !lastIds?.has(id) : null),
    [checking, lastIds],
  );
  return {
    rows: useMemo(() => marked(rows, approvals, unanswered), [rows, approvals, unanswered]),
    boardRows: useMemo(
      () => marked(boardRows, approvals, unanswered),
      [boardRows, approvals, unanswered],
    ),
    openRecord: useMemo(
      () => (openRecord ? markOne(openRecord, approvals, unanswered) : null),
      [openRecord, approvals, unanswered],
    ),
    reload: pending.reload,
  };
}
