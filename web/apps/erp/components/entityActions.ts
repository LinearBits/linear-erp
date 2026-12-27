import type { ErpActionInput, ErpEntityAction, ErpRecord } from '@erp/kit/entity';
import { nounInSentence } from '@erp/kit/entity';
import {
  archiveEntity,
  callErpFunction,
  restoreEntity,
  updateEntity,
} from '@erp-platform/api/client';

/** Thrown by an action's `run` when the server wants a reason first (a sole approver's own adjustment). */
export class ReasonRequired extends Error {
  readonly prompt: string;

  constructor(prompt: string, message: string) {
    super(message);
    this.name = 'ReasonRequired';
    this.prompt = prompt;
  }
}

function recordId(record: ErpRecord): string {
  const id = typeof record.id === 'string' ? record.id.trim() : '';
  if (!id) throw new Error('This record has no id.');
  return id;
}

/** An action that runs an ERP function with the record's id (as `idKey`) and the typed reason (as `reasonKey`). */
export function callForRecord(
  fn: string,
  options: { readonly idKey?: string; readonly reasonKey?: string } = {},
) {
  return (record: ErpRecord, input: ErpActionInput) =>
    callErpFunction(fn, {
      [options.idKey ?? 'id']: recordId(record),
      ...(input.reason ? { [options.reasonKey ?? 'reason']: input.reason } : {}),
    });
}

/** An action for records whose status is an ordinary save (quotations, orders, invoices). */
export function saveStatus(entity: string, status: string, statusField = 'status') {
  return (record: ErpRecord) => updateEntity(entity, recordId(record), { [statusField]: status });
}

export function archiveRecordAction(entity: string, noun: string): ErpEntityAction {
  return {
    id: 'archive',
    label: 'Archive',
    confirm: `Archive this ${nounInSentence(noun)}? It will be removed from active lists.`,
    done: `${noun} archived`,
    run: (record) => archiveEntity(entity, recordId(record)),
  };
}

/** Brings an archived record back into the active lists. Offered on archived records only. */
export function restoreRecordAction(entity: string, noun: string): ErpEntityAction {
  return {
    id: 'restore',
    label: 'Restore',
    confirm: `Restore this ${nounInSentence(noun)}? It will show in active lists again.`,
    done: `${noun} restored`,
    run: (record) => restoreEntity(entity, recordId(record)),
  };
}

/** Books a draft document's income or cost to a branch, a department or a project. */
export function costCenterAction(entity: string): ErpEntityAction {
  return {
    id: 'cost-center',
    label: 'Set cost center',
    from: ['draft'],
    input: {
      key: 'cost_center_id',
      label: 'Cost center',
      type: 'ref',
      refEntity: 'CostCenter',
      refFilter: { status: 'active' },
      required: true,
    },
    run: (record, input) => updateEntity(entity, recordId(record), { cost_center_id: input.value }),
    done: 'Cost center set',
  };
}

const said = (result: unknown, field: string): string => {
  const value = result && typeof result === 'object' ? (result as ErpRecord)[field] : null;
  return typeof value === 'string' ? value.trim() : '';
};

/**
 * What to tell the user an action did. A save the server turned into an
 * approval request (a credit limit, discount or minimum-price hold) says so,
 * and one that went through with a warning gives the warning.
 */
export function actionDoneText(action: ErpEntityAction, result: unknown): string {
  const held = said(result, 'status') === 'pending_approval';
  const note = said(result, held ? 'approval_note' : 'warning');
  return [held ? 'Sent for approval' : action.done, note].filter(Boolean).join('. ');
}

/** A warning stands out among the messages of what went well. */
export const actionDoneTone = (result: unknown): 'warn' | 'success' =>
  said(result, 'warning') ? 'warn' : 'success';
