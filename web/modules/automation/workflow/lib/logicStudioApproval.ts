import { erpRequest } from '@erp-platform/api/client';
import { unwrapData } from '@erp-platform/api/http';
import { LOGIC_KEY, saidSummary } from './logicStudio';
import { finiteNumber, objects, record, text } from './value';
import { tenantPath } from './workflowApi';

/**
 * Changes of rules that wait for a second person, and the company's choice to
 * ask for one. A change was checked when it was sent; what runs keeps running
 * until somebody else approves it.
 */

export const PENDING_RULES_KEY = `${LOGIC_KEY}pending`;
export const APPROVAL_GATE_KEY = `${LOGIC_KEY}approval-gate`;

export interface PendingRuleChange {
  readonly id: string;
  readonly ruleKey: string;
  readonly number: number | null;
  readonly summary: string;
  readonly submittedById: string;
  /** Empty when the server cannot say who that is. */
  readonly submittedByName: string;
  readonly submittedAt: string;
  /** The rule as it would run: `{ graph, tables }`. */
  readonly content: unknown;
}

export interface ApprovalGate {
  readonly enabled: boolean;
  readonly canChange: boolean;
}

export function parsePendingChanges(raw: unknown): PendingRuleChange[] {
  const list = Array.isArray(raw) ? raw : record(raw)['revisions'];
  return objects<Record<string, unknown>>(list)
    .map((change) => ({
      id: text(change['id']),
      ruleKey: text(change['resourceId']),
      number: finiteNumber(change['revisionNumber']),
      summary: saidSummary(text(change['changeSummary'])),
      submittedById: text(change['submittedById']) || text(change['createdById']),
      submittedByName: text(change['submittedByName']),
      submittedAt: text(change['submittedAt']) || text(change['createdAt']),
      content: change['content'],
    }))
    .filter((change) => change.id !== '' && change.ruleKey !== '');
}

export async function listPendingRuleChanges(signal?: AbortSignal): Promise<PendingRuleChange[]> {
  return parsePendingChanges(
    unwrapData<unknown>(await erpRequest(tenantPath('/logic/revisions/pending'), { signal })),
  );
}

type Verdict = 'approve' | 'reject' | 'withdraw';

/** Approves a change, sends it back, or takes one's own back. */
export async function decideRuleChange(
  change: Pick<PendingRuleChange, 'id' | 'ruleKey'>,
  verdict: Verdict,
  reason = '',
): Promise<void> {
  const path = `/logic/${encodeURIComponent(change.ruleKey)}/revisions/${encodeURIComponent(change.id)}/${verdict}`;
  await erpRequest(tenantPath(path), {
    method: 'POST',
    body: verdict === 'approve' ? {} : { reason: reason.trim() },
  });
}

const parseGate = (raw: unknown): ApprovalGate => {
  const body = record(raw);
  return { enabled: body['enabled'] === true, canChange: body['canChange'] === true };
};

export async function fetchApprovalGate(signal?: AbortSignal): Promise<ApprovalGate> {
  return parseGate(
    unwrapData<unknown>(await erpRequest(tenantPath('/logic/approval-gate'), { signal })),
  );
}

export async function setApprovalGate(enabled: boolean): Promise<void> {
  await erpRequest(tenantPath('/logic/approval-gate'), { method: 'PUT', body: { enabled } });
}
