import type { ErpRecord } from '@erp/kit/entity';
import type { ChainProgress } from './approvalChain';

/** What sent a request to its approvers: an approval chain, a rule, or a step of a workflow. */
export interface RequestSource {
  readonly kind: 'chain' | 'rule' | 'workflow';
  /** The chain, the rule's key, or the workflow. */
  readonly id: string;
  /** Its name as the request keeps it; empty for a rule. */
  readonly name: string;
}

const WORKFLOW = 'workflow:';
const RULE = 'rule:';
/** A module's own way to approve, used while the company has set up none. */
const STANDARD = 'default:';
const ROUTING_RULE = 'approval.route';

/**
 * Read from the chain the request was routed by, whose id says who made it. A
 * request the routing rule sent without a chain says so in its payload; one
 * that went to the administrators because nothing else covered it has none.
 */
export function requestSource(
  row: ErpRecord,
  progress: Pick<ChainProgress, 'chainId' | 'chainName'> | null,
): RequestSource | null {
  const id = progress?.chainId ?? '';
  const name = progress?.chainName ?? '';
  if (id.startsWith(WORKFLOW)) return { kind: 'workflow', id: id.slice(WORKFLOW.length), name };
  if (id.startsWith(RULE)) return { kind: 'rule', id: id.slice(RULE.length), name: '' };
  if (id.startsWith(STANDARD)) return null;
  if (id) return { kind: 'chain', id, name };
  const payload = row['raw_payload'];
  return payload && typeof payload === 'object' && 'used_logic' in payload && payload.used_logic
    ? { kind: 'rule', id: ROUTING_RULE, name: '' }
    : null;
}
