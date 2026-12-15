import { describe, expect, it } from 'vitest';
import { checkRows, rowsFromValue, visibleRowFields, type RowDraft } from '@erp/kit/rows';
import type { ErpEntityField } from '@erp/kit/entity';
import { APPROVAL_STAGE_ROWS, approverParts } from './approvalStages';

const field: ErpEntityField = {
  key: 'stages',
  label: 'Stages',
  type: 'json',
  required: true,
  rows: APPROVAL_STAGE_ROWS,
};
const save = (rows: readonly RowDraft[]) => checkRows(field, rows);
const shown = (row: RowDraft) => visibleRowFields(APPROVAL_STAGE_ROWS, row).map((f) => f.key);

describe('approval chain stages', () => {
  it('round-trips stages as the chain stores them', () => {
    const stored = [
      {
        name: 'Supervisor approval',
        approver: { type: 'role', role: 'supervisor' },
        required_approvals: 2,
      },
      {
        name: 'Regional sign-off',
        approver: {
          type: 'role',
          role: 'role-123',
          base_role: 'manager',
          name: 'Regional manager',
        },
        required_approvals: 1,
        sla_hours: 48,
        escalate_to: { type: 'user', user_id: 'user-9' },
      },
      { name: 'Owner', approver: { type: 'user', user_id: 'user-1' }, required_approvals: 1 },
    ];
    const rows = rowsFromValue(field, JSON.stringify(stored));
    expect(rows[1]).toMatchObject({
      approver: 'custom',
      role_id: 'role-123',
      sla_hours: '48',
      escalate: 'user',
      escalate_user_id: 'user-9',
    });
    expect(save(rows).value).toEqual([
      stored[0],
      {
        name: 'Regional sign-off',
        approver: { type: 'role', role: 'role-123' },
        required_approvals: 1,
        sla_hours: 48,
        escalate_to: { type: 'user', user_id: 'user-9' },
      },
      stored[2],
    ]);
  });

  it('reads a built-in role in any case and a missing approver as unchosen', () => {
    expect(approverParts({ type: 'role', role: ' Company_Admin ' }).kind).toBe('company_admin');
    expect(approverParts({ type: 'role', role: 'Store lead' })).toEqual({
      kind: 'custom',
      roleId: 'Store lead',
      userId: '',
    });
    expect(approverParts(null).kind).toBe('');
    expect(save(rowsFromValue(field, [{ name: 'Check' }])).message).toBe(
      'Stage 1: choose approved by.',
    );
  });

  it('shows the picker for the chosen approver, and escalation only with a time limit', () => {
    const row = rowsFromValue(field, [
      { name: 'A', approver: { type: 'role', role: 'manager' } },
    ])[0]!;
    expect(shown(row)).toEqual(['name', 'approver', 'required_approvals', 'sla_hours']);
    expect(shown({ ...row, approver: 'user' })).toEqual([
      'name',
      'approver',
      'user_id',
      'sla_hours',
    ]);
    expect(shown({ ...row, approver: 'custom', sla_hours: '8', escalate: 'custom' })).toEqual([
      'name',
      'approver',
      'role_id',
      'required_approvals',
      'sla_hours',
      'escalate',
      'escalate_role_id',
    ]);
  });

  it('saves one approval for a person and drops escalation without a time limit', () => {
    const rows: RowDraft[] = [
      {
        name: 'Owner',
        approver: 'user',
        user_id: 'u-1',
        required_approvals: '3',
        sla_hours: '',
        escalate: 'manager',
      },
    ];
    expect(save(rows).value).toEqual([
      { name: 'Owner', approver: { type: 'user', user_id: 'u-1' }, required_approvals: 1 },
    ]);
  });

  it('checks the limits the chain service holds', () => {
    const base = { name: 'A', approver: 'manager', required_approvals: '1', sla_hours: '' };
    expect(save([{ ...base, required_approvals: '11' }]).message).toBe(
      'Stage 1: approvals needed must be between 1 and 10.',
    );
    expect(save([{ ...base, sla_hours: '721' }]).message).toBe(
      'Stage 1: set a time limit of at most 720 hours, or leave it empty for no limit.',
    );
    expect(save([{ ...base, name: 'x'.repeat(81) }]).message).toBe(
      'Stage 1: keep the stage name to 80 characters.',
    );
    expect(save([{ ...base, sla_hours: '4', escalate: 'custom' }]).message).toBe(
      'Stage 1: choose escalation role.',
    );
    expect(save([]).message).toBe('Add at least one stage.');
    expect(save(Array.from({ length: 11 }, () => base)).message).toBe('Keep at most 10 stages.');
  });
});
