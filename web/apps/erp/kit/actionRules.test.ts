import { describe, expect, it } from 'vitest';
import {
  actionAvailable,
  actionConfirmTitle,
  actionsAwaitApproval,
  actionWhenFields,
  allGates,
  notAwaitingApproval,
  notAwaitingOthersApproval,
  notSelfApproved,
  notViewersOwn,
  onceStarted,
  pendingApprovalOf,
  PENDING_APPROVAL_FIELD,
  pluralNoun,
  skippedNote,
  type ErpActionContext,
} from './actionRules';
import type { ErpEntityAction } from './entity';

const now = new Date('2026-12-12T10:00:00Z');
const me: ErpActionContext = { userId: 'u-me', employeeIds: ['e-me'], roles: ['manager'], now };
const action = (gate: Partial<ErpEntityAction> = {}): ErpEntityAction => ({
  id: 'approve',
  label: 'Approve',
  done: 'Approved',
  run: async () => undefined,
  ...gate,
});

describe('actionAvailable', () => {
  it('offers an action without a rule on every record', () => {
    expect(actionAvailable(action(), {}, me)).toBe(true);
  });

  it('collects the fields the rules read, once each', () => {
    const own = notViewersOwn({ employees: ['employee_id'] }, 'Not yours');
    expect(
      actionWhenFields([action(own), action(own), action(onceStarted('starts_at', 'Later'))]),
    ).toEqual(['employee_id', 'starts_at']);
  });
});

describe('notViewersOwn', () => {
  const gate = notViewersOwn({ users: ['created_by_id'], employees: ['employee_id'] }, 'Not yours');
  const offered = (record: Record<string, unknown>, ctx = me) =>
    actionAvailable(action(gate), record, ctx);

  it('hides the action on a record the viewer is the employee on, or entered', () => {
    expect(offered({ employee_id: 'e-me' })).toBe(false);
    expect(offered({ created_by_id: ' u-me ' })).toBe(false);
  });

  it('offers it on someone else’s record, and while the viewer is unknown', () => {
    expect(offered({ employee_id: 'e-2', created_by_id: 'u-2' })).toBe(true);
    expect(offered({ employee_id: 'e-me' }, { now })).toBe(true);
    expect(offered({ employee_id: '' }, { ...me, employeeIds: [''] })).toBe(true);
  });

  it('offers administrators their own under the shared rule', () => {
    const shared = action(notSelfApproved('Not yours'));
    expect(actionAvailable(shared, { submitted_by: 'u-me' }, me)).toBe(false);
    expect(
      actionAvailable(shared, { submitted_by: 'u-me' }, { ...me, roles: ['platform_admin'] }),
    ).toBe(true);
    // Whether nobody else could is the server's to know.
    expect(
      actionAvailable(shared, { submitted_by: 'u-me' }, { ...me, roles: ['company_admin'] }),
    ).toBe(true);
    expect(actionAvailable(shared, { submitted_by: 'u-me' }, { ...me, roles: ['manager'] })).toBe(
      false,
    );
  });
});

describe('onceStarted', () => {
  const complete = action(onceStarted('appointment_start', 'Not yet', 15 * 60_000));

  it('hides the action until the time plus its grace has passed', () => {
    expect(actionAvailable(complete, { appointment_start: '2026-12-12T09:50:00Z' }, me)).toBe(
      false,
    );
    expect(actionAvailable(complete, { appointment_start: '2026-12-12T09:45:00Z' }, me)).toBe(true);
  });

  it('leaves a record without a usable time to the server', () => {
    expect(actionAvailable(complete, {}, me)).toBe(true);
    expect(actionAvailable(complete, { appointment_start: 'soon' }, me)).toBe(true);
  });
});

describe('confirmation words', () => {
  it('names the record in a step’s question', () => {
    expect(actionConfirmTitle('Cancel', 'Appointment')).toBe('Cancel this appointment?');
    expect(actionConfirmTitle('Mark completed', 'Appointment')).toBe(
      'Mark this appointment completed?',
    );
    expect(actionConfirmTitle('Send back', 'Performance review')).toBe(
      'Send this performance review back?',
    );
    expect(actionConfirmTitle('Cancel appointment', 'Appointment')).toBe(
      'Cancel this appointment?',
    );
    expect(actionConfirmTitle('Paid in cash', 'Commission entry')).toBe(
      'Paid in cash for this commission entry?',
    );
    expect(actionConfirmTitle('Approve', 'Leave request', 3)).toBe(
      'Approve these 3 leave requests?',
    );
  });

  it('puts nouns in the plural', () => {
    expect(pluralNoun('Commission entry')).toBe('commission entries');
    expect(pluralNoun('Purchase order')).toBe('purchase orders');
    expect(pluralNoun('Box')).toBe('boxes');
    expect(pluralNoun('Day')).toBe('days');
  });

  it('says how many records a bulk run skipped and why', () => {
    expect(skippedNote(0, 'Not yours')).toBe('');
    expect(skippedNote(2, "You can't approve your own leave request.")).toBe(
      "2 skipped: you can't approve your own leave request.",
    );
    expect(skippedNote(1, undefined)).toBe('1 skipped.');
  });
});

describe('waiting for an approval request', () => {
  const waiting = (canDecide: boolean) => ({
    id: 'r1',
    employee_id: 'e-2',
    [PENDING_APPROVAL_FIELD]: { approvalId: 'ap-1', requestedByMe: false, canDecide },
  });

  it('hides a decision the server refuses while a request waits', () => {
    const gate = action(notAwaitingApproval());
    expect(actionAvailable(gate, { id: 'r1' }, me)).toBe(true);
    expect(actionAvailable(gate, waiting(false), me)).toBe(false);
    expect(actionAvailable(gate, waiting(true), me)).toBe(false);
    expect(pendingApprovalOf(waiting(true))?.approvalId).toBe('ap-1');
    expect(pendingApprovalOf({ [PENDING_APPROVAL_FIELD]: { approvalId: '' } })).toBeNull();
  });

  it('keeps a decision that decides the request for whoever decides its stage', () => {
    const gate = action(notAwaitingOthersApproval());
    expect(actionAvailable(gate, { id: 'r1' }, me)).toBe(true);
    expect(actionAvailable(gate, waiting(true), me)).toBe(true);
    expect(actionAvailable(gate, waiting(false), me)).toBe(false);
  });

  it('never asks a list for the field, and says which lists read the requests', () => {
    const gated = action(notAwaitingApproval());
    const own = action(notViewersOwn({ employees: ['employee_id'] }, 'Not yours'));
    expect(actionWhenFields([gated, own])).toEqual(['employee_id']);
    expect(actionsAwaitApproval([own])).toBe(false);
    expect(actionsAwaitApproval([own, gated])).toBe(true);
  });

  it('combines gates: offered where all are, with every reason for a bulk run', () => {
    const gate = allGates(
      notViewersOwn({ employees: ['employee_id'] }, "You can't approve your own leave request."),
      notAwaitingApproval(),
    );
    expect(gate.whenFields).toEqual(['employee_id', PENDING_APPROVAL_FIELD]);
    expect(actionAvailable(action(gate), { employee_id: 'e-2' }, me)).toBe(true);
    expect(actionAvailable(action(gate), { employee_id: 'e-me' }, me)).toBe(false);
    expect(actionAvailable(action(gate), waiting(true), me)).toBe(false);
    expect(skippedNote(2, gate.unavailableReason)).toBe(
      "2 skipped: you can't approve your own leave request; waiting for its approvers in Approvals.",
    );
  });
});
