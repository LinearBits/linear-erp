import type { EntityActionContext } from '@linearbits/sdk';
import { nounInSentence, type ErpEntityAction, type ErpRecord } from './entity';

/**
 * When a record's lifecycle step is offered (`ErpEntityAction.when`): who is
 * acting and when, the rules modules gate their steps with (not on your own
 * request, not before it starts), and the words a step's confirmation and a
 * bulk run use. The server still checks every call; a rule only hides a step
 * it would refuse.
 */

export type ErpActionContext = EntityActionContext;

/** The parts of an action that decide when it is offered. */
export type ActionGate = Pick<ErpEntityAction, 'when' | 'whenFields' | 'unavailableReason'>;

/** Whether `action` is offered on `record` now. An action without `when` always is. */
export function actionAvailable(
  action: ErpEntityAction,
  record: ErpRecord,
  ctx: ErpActionContext,
): boolean {
  return !action.when || action.when(record, ctx);
}

/**
 * Where a record's approval request stands (`getPendingApprovals`), set on the
 * rows of a list whose actions wait for it (`notAwaitingApproval`). It is not
 * a stored field: no list asks the server for it.
 */
export const PENDING_APPROVAL_FIELD = 'pending_approval';

/**
 * Marks a record whose pending approval request is still being looked up:
 * actions that wait for the answer stay hidden until it comes, so none shows
 * for a moment and then disappears.
 */
export const PENDING_APPROVAL_CHECKING = 'checking';

const approvalUnknown = (record: ErpRecord) =>
  record[PENDING_APPROVAL_FIELD] === PENDING_APPROVAL_CHECKING;

/** The approval request a record waits for. */
export interface PendingApproval {
  readonly approvalId: string;
  /** The viewer sent the request or entered the record. */
  readonly requestedByMe: boolean;
  /** The viewer decides the request now (its chain stage's approver, say). */
  readonly canDecide: boolean;
}

/** The approval request `record` waits for, once its list has read it. */
export function pendingApprovalOf(record: ErpRecord): PendingApproval | null {
  const value = record[PENDING_APPROVAL_FIELD] as Partial<PendingApproval> | null | undefined;
  return value &&
    typeof value === 'object' &&
    typeof value.approvalId === 'string' &&
    value.approvalId
    ? (value as PendingApproval)
    : null;
}

/** The record fields the actions' `when` read, for a list to fetch with each row. */
export function actionWhenFields(actions: readonly ErpEntityAction[]): string[] {
  return [...new Set(actions.flatMap((action) => action.whenFields ?? []))].filter(
    (field) => field !== PENDING_APPROVAL_FIELD,
  );
}

/** Whether an action waits for its record's approval request, so its list reads them. */
export function actionsAwaitApproval(actions: readonly ErpEntityAction[]): boolean {
  return actions.some((action) => action.whenFields?.includes(PENDING_APPROVAL_FIELD) === true);
}

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

/** Whose record it is: the fields holding a user id and those holding an employee id. */
export interface RecordOwner {
  readonly users?: readonly string[] | undefined;
  readonly employees?: readonly string[] | undefined;
}

/** Whether a user field of `record` holds the viewer's id, or an employee field one of their employee records. */
export function isViewersRecord(
  record: ErpRecord,
  ctx: ErpActionContext,
  owner: RecordOwner,
): boolean {
  const userId = text(ctx.userId);
  if (userId && owner.users?.some((key) => text(record[key]) === userId)) return true;
  const mine = new Set((ctx.employeeIds ?? []).map(text).filter(Boolean));
  return mine.size > 0 && (owner.employees ?? []).some((key) => mine.has(text(record[key])));
}

/** Offered only on records that are not the viewer's own: the server refuses deciding those. */
export function notViewersOwn(owner: RecordOwner, reason: string): ActionGate {
  return {
    when: (record, ctx) => !isViewersRecord(record, ctx, owner),
    whenFields: [...(owner.users ?? []), ...(owner.employees ?? [])],
    unavailableReason: reason,
  };
}

/** Whether the session acts in one of `roles` (lowercase), as its role or a custom role's base. */
export function viewerHasRole(ctx: ErpActionContext, roles: readonly string[]): boolean {
  return (ctx.roles ?? []).some((role) => roles.includes(role.trim().toLowerCase()));
}

/** Roles that administer a company (approval chains' `IsAdminRole`). */
export const COMPANY_ADMIN_ROLES: readonly string[] = [
  'company_admin',
  'admin',
  'tenant_admin',
  'owner',
];

/** Whose record it is to the server's shared self-approval rule (`RejectSelfApproval`). */
const SELF_APPROVAL_OWNER: RecordOwner = {
  users: ['user_id', 'created_by', 'created_by_id', 'submitted_by'],
  employees: ['employee_id'],
};

/**
 * The server's shared self-approval rule: nobody decides a record that is
 * theirs or that they entered, except a platform administrator, and a company
 * administrator when nobody else could. Who else could is the server's to
 * know, so an administrator is offered it and told when it is refused.
 */
export function notSelfApproved(reason: string, owner = SELF_APPROVAL_OWNER): ActionGate {
  const own = notViewersOwn(owner, reason);
  return {
    ...own,
    when: (record, ctx) =>
      viewerHasRole(ctx, ['platform_admin', ...COMPANY_ADMIN_ROLES]) ||
      !isViewersRecord(record, ctx, owner),
  };
}

/**
 * Offered only while no approval request waits for the record: its approvers
 * decide it in Approvals, and the server refuses the record's own decision
 * (approve, reject, issue, complete…) meanwhile. Until the list has read the
 * record's requests, the action is offered.
 */
export function notAwaitingApproval(reason = 'Waiting for its approvers in Approvals'): ActionGate {
  return {
    when: (record) => !approvalUnknown(record) && !pendingApprovalOf(record),
    whenFields: [PENDING_APPROVAL_FIELD],
    unavailableReason: reason,
  };
}

/**
 * For an action that decides the record's approval request when one waits
 * (an expense's approve and reject): offered while none waits, or while the
 * one that waits is the viewer's to decide now.
 */
export function notAwaitingOthersApproval(
  reason = 'Waiting for its approvers in Approvals',
): ActionGate {
  return {
    when: (record) => !approvalUnknown(record) && pendingApprovalOf(record)?.canDecide !== false,
    whenFields: [PENDING_APPROVAL_FIELD],
    unavailableReason: reason,
  };
}

const sentenceTail = (text: string) => text.charAt(0).toLowerCase() + text.slice(1);

/** Offered only where every gate offers it; a bulk run names each gate's reason. */
export function allGates(...gates: readonly ActionGate[]): ActionGate {
  const reasons = gates
    .map((gate) => (gate.unavailableReason ?? '').trim().replace(/\.$/, ''))
    .filter(Boolean)
    .map((reason, index) => (index === 0 ? reason : sentenceTail(reason)));
  return {
    when: (record, ctx) => gates.every((gate) => !gate.when || gate.when(record, ctx)),
    whenFields: [...new Set(gates.flatMap((gate) => gate.whenFields ?? []))],
    unavailableReason: reasons.length ? reasons.join('; ') : undefined,
  };
}

function instantOf(value: unknown): number | null {
  if (typeof value !== 'string' || !value.trim()) return null;
  const at = Date.parse(value);
  return Number.isFinite(at) ? at : null;
}

/**
 * Offered once the date-time in `field`, plus `graceMs`, has passed (an
 * appointment is completed only after it starts). A record without one keeps
 * the step, and the server decides.
 */
export function onceStarted(field: string, reason: string, graceMs = 0): ActionGate {
  return {
    when: (record, ctx) => {
      const at = instantOf(record[field]);
      return at === null || ctx.now.getTime() >= at + graceMs;
    },
    whenFields: [field],
    unavailableReason: reason,
  };
}

/** A record noun in the plural, inside a sentence: "leave requests", "commission entries". */
export function pluralNoun(noun: string): string {
  const word = nounInSentence(noun);
  if (/[^aeiou]y$/i.test(word)) return `${word.slice(0, -1)}ies`;
  if (/(s|x|z|ch|sh)$/i.test(word)) return `${word}es`;
  return `${word}s`;
}

/** Words that follow the record in a step's question: "Send this review back?". */
const AFTER_RECORD = new Set([
  'as',
  'back',
  'down',
  'for',
  'into',
  'off',
  'on',
  'out',
  'over',
  'short',
  'to',
  'up',
]);

/**
 * The question a step's confirmation asks, naming what it acts on: "Cancel
 * this appointment?", "Mark this appointment completed?", "Send this
 * performance review back?", "Approve these 3 leave requests?".
 */
export function actionConfirmTitle(label: string, noun: string, count = 1): string {
  const target =
    count === 1 ? `this ${nounInSentence(noun)}` : `these ${count} ${pluralNoun(noun)}`;
  const [verb = '', ...rest] = label.trim().split(/\s+/);
  if (!verb) return `Continue with ${target}?`;
  const nounWords = nounInSentence(noun).toLowerCase().split(' ');
  if (rest.every((word) => nounWords.includes(word.toLowerCase()))) return `${verb} ${target}?`;
  if (verb.toLowerCase() === 'mark' || AFTER_RECORD.has(rest[0]!.toLowerCase()))
    return `${verb} ${target} ${rest.join(' ')}?`;
  return `${label.trim()} for ${target}?`;
}

/** What a bulk run says about the records it left out: "2 skipped: you can't approve your own leave request." */
export function skippedNote(skipped: number, reason: string | undefined): string {
  if (skipped <= 0) return '';
  const why = (reason ?? '').trim().replace(/\.$/, '');
  return why
    ? `${skipped} skipped: ${why.charAt(0).toLowerCase()}${why.slice(1)}.`
    : `${skipped} skipped.`;
}
