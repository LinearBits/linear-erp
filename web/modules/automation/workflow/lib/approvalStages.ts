import type { EntityFieldOption, EntityRecord } from '@linearbits/sdk';
import type { EntityRows } from '@erp/kit/rows';

/**
 * An approval chain's stages in the chain form, stored the way the
 * approvalchain package reads them (`Normalize`): in order, each with a name
 * (at most 80 characters), an approver (`{type: 'role', role}` for a built-in
 * approver role or a custom role's id, `{type: 'user', user_id}`), 1 to 10
 * required approvals (1 for a person), and an optional time limit of up to 720
 * hours with someone to escalate to. One to ten stages.
 */

const BUILT_IN_ROLES = ['supervisor', 'manager', 'company_admin'];
const MAX_NAME = 80;
const MAX_APPROVALS = 10;
const MAX_HOURS = 720;

const APPROVERS: readonly EntityFieldOption[] = [
  { value: 'supervisor', label: 'Supervisor' },
  { value: 'manager', label: 'Manager' },
  { value: 'company_admin', label: 'Company admin' },
  { value: 'custom', label: 'A custom role' },
  { value: 'user', label: 'One person' },
];

interface ApproverParts {
  readonly kind: string;
  readonly roleId: string;
  readonly userId: string;
}

const text = (value: unknown) => (typeof value === 'string' ? value.trim() : '');

/** A stored approver as the form's choice: a built-in role, a custom role, or a person. */
export function approverParts(approver: unknown): ApproverParts {
  const none = { kind: '', roleId: '', userId: '' };
  if (!approver || typeof approver !== 'object') return none;
  const record = approver as Record<string, unknown>;
  if (text(record['type']).toLowerCase() === 'user')
    return { ...none, kind: 'user', userId: text(record['user_id']) };
  const role = text(record['role']);
  if (BUILT_IN_ROLES.includes(role.toLowerCase())) return { ...none, kind: role.toLowerCase() };
  return role ? { ...none, kind: 'custom', roleId: role } : none;
}

function approverItem(kind: unknown, roleId: unknown, userId: unknown): EntityRecord {
  if (kind === 'user') return { type: 'user', user_id: userId };
  if (kind === 'custom') return { type: 'role', role: roleId };
  return { type: 'role', role: kind };
}

const hasLimit = (row: EntityRecord) => Number(row['sla_hours']) > 0;

/** A stored stage as a row. */
export function stageToRow(item: unknown): EntityRecord {
  const stage = item && typeof item === 'object' ? (item as Record<string, unknown>) : {};
  const {
    name,
    approver,
    required_approvals: approvals,
    sla_hours: hours,
    escalate_to: escalateTo,
    ...rest
  } = stage;
  const by = approverParts(approver);
  const escalate = approverParts(escalateTo);
  return {
    ...rest,
    name,
    approver: by.kind,
    role_id: by.roleId,
    user_id: by.userId,
    required_approvals: approvals ?? 1,
    sla_hours: Number(hours) > 0 ? hours : null,
    escalate: escalate.kind,
    escalate_role_id: escalate.roleId,
    escalate_user_id: escalate.userId,
  };
}

/** A row's typed values as the stage the chain stores. */
export function rowToStage(row: EntityRecord): EntityRecord {
  const {
    name,
    approver,
    role_id: roleId,
    user_id: userId,
    required_approvals: approvals,
    sla_hours: hours,
    escalate,
    escalate_role_id: escalateRoleId,
    escalate_user_id: escalateUserId,
    ...rest
  } = row;
  const stage: Record<string, unknown> = {
    ...rest,
    name,
    approver: approverItem(approver, roleId, userId),
    required_approvals: approver === 'user' ? 1 : (approvals ?? 1),
  };
  if (typeof hours === 'number' && hours > 0) {
    stage['sla_hours'] = hours;
    if (escalate) stage['escalate_to'] = approverItem(escalate, escalateRoleId, escalateUserId);
  }
  return stage;
}

export const APPROVAL_STAGE_ROWS: EntityRows = {
  noun: 'stage',
  min: 1,
  max: 10,
  empty: 'No stages yet. A chain needs at least one.',
  fields: [
    {
      key: 'name',
      label: 'Stage',
      type: 'text',
      required: true,
      placeholder: 'Manager approval',
    },
    {
      key: 'approver',
      label: 'Approved by',
      type: 'enum',
      required: true,
      defaultValue: 'supervisor',
      options: APPROVERS,
    },
    {
      key: 'role_id',
      label: 'Custom role',
      type: 'ref',
      refEntity: 'Role',
      refFilter: { is_system_role: false },
      required: true,
      when: (row) => row['approver'] === 'custom',
    },
    {
      key: 'user_id',
      label: 'Person',
      type: 'ref',
      refEntity: 'User',
      required: true,
      when: (row) => row['approver'] === 'user',
    },
    {
      key: 'required_approvals',
      label: 'Approvals needed',
      type: 'integer',
      required: true,
      defaultValue: 1,
      when: (row) => row['approver'] !== 'user',
    },
    {
      key: 'sla_hours',
      label: 'Time limit (hours)',
      type: 'integer',
      placeholder: 'No limit',
    },
    {
      key: 'escalate',
      label: 'If overdue, also ask',
      type: 'enum',
      options: APPROVERS,
      when: hasLimit,
    },
    {
      key: 'escalate_role_id',
      label: 'Escalation role',
      type: 'ref',
      refEntity: 'Role',
      refFilter: { is_system_role: false },
      required: true,
      when: (row) => hasLimit(row) && row['escalate'] === 'custom',
    },
    {
      key: 'escalate_user_id',
      label: 'Escalation person',
      type: 'ref',
      refEntity: 'User',
      required: true,
      when: (row) => hasLimit(row) && row['escalate'] === 'user',
    },
  ],
  toRow: stageToRow,
  toItem: rowToStage,
  check: (row) => {
    if ([...String(row['name'] ?? '')].length > MAX_NAME)
      return `Keep the stage name to ${MAX_NAME} characters.`;
    const approvals = row['required_approvals'];
    if (typeof approvals === 'number' && (approvals < 1 || approvals > MAX_APPROVALS))
      return `Approvals needed must be between 1 and ${MAX_APPROVALS}.`;
    const hours = row['sla_hours'];
    if (typeof hours === 'number' && (hours < 0 || hours > MAX_HOURS))
      return `Set a time limit of at most ${MAX_HOURS} hours, or leave it empty for no limit.`;
    return null;
  },
};
