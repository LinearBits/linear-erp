import type { UiTone } from '@linearbits/sdk/ui';
import { decisionWords } from '@erp/components/automationWords';
import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun, pickRecordLabel } from '@erp/kit/entity';
import { countOf, formatDateTime } from '@erp/kit/format';
import type { AutomationCatalog } from './automationCatalog';
import { aRecord, findField, fieldText, type FieldChoice } from './recordFields';
import type { RunStep } from './runTimeline';
import { exitsOf } from './stepKinds';
import { answeredRecordType } from './stepOutputs';
import { readStepValue, valueWords } from './stepValues';
import { roleLabel } from './ruleRoles';
import { stepSummary } from './stepWords';
import { finiteNumber, record, text } from './value';

/** What a step of a run decided, or did, in words. */
export interface StepResult {
  readonly label: string;
  readonly tone: UiTone;
  readonly detail: string;
  /** The id of the person who decided, or who is asked to. */
  readonly person?: string | undefined;
  /** Somebody answers it in the approvals inbox. */
  readonly inbox?: boolean | undefined;
  /** The record it made or changed. */
  readonly about?:
    | { readonly type: string; readonly id: string; readonly name: string }
    | undefined;
}

type Known = Pick<AutomationCatalog, 'rules' | 'decisionTables'> | undefined;
type Values = Readonly<Record<string, unknown>>;

const says = (value: unknown): value is string | number | boolean =>
  (typeof value === 'string' && value.trim() !== '') ||
  typeof value === 'number' ||
  typeof value === 'boolean';

/** "Tier: Gold, Discount: 5": the plain answers of a table or a rule. */
function answersInWords(answers: Values, labels: readonly FieldChoice[]): string {
  return Object.entries(answers)
    .filter(([, value]) => says(value))
    .map(([name, value]) => {
      const words = valueWords(readStepValue(value) ?? undefined);
      return `${findField(labels, name)?.label ?? fieldText(name)}: ${words}`;
    })
    .join(', ');
}

function decided(answers: Values, labels: readonly FieldChoice[], nothing: string): StepResult {
  const detail = answersInWords(answers, labels);
  return detail
    ? { label: 'Decided', tone: 'accent', detail }
    : { label: nothing, tone: 'default', detail: '' };
}

/** What a rule on a record or an action can answer; any other rule answers fields of its own. */
const VERDICT = ['allowed', 'require_role', 'set', 'message'];

function ruleResult(outputs: Values, params: Values, known: Known): StepResult {
  const answers = record(outputs['output']);
  const rule = known?.rules.find(({ key }) => key === params['ruleKey']);
  return VERDICT.some((name) => name in answers)
    ? decisionWords({ status: 'success', output: answers, error: '' })
    : decided(answers, rule?.answers ?? [], 'Decided nothing');
}

function tableResult(outputs: Values, params: Values, known: Known): StepResult {
  const table = known?.decisionTables.find(({ id }) => id === params['tableId']);
  return decided(
    record(outputs['output']),
    (table?.outputs ?? []).map(({ field, name }) => ({ name: field, label: name || field })),
    'No row fits',
  );
}

function approvalResult(outputs: Values): StepResult | null {
  const decision = text(outputs['decision']);
  if (!decision) return null;
  const reason = text(outputs['reason']);
  return {
    ...(decision === 'approved'
      ? { label: 'Approved', tone: 'good' as const }
      : { label: 'Rejected', tone: 'bad' as const }),
    detail: reason ? `“${reason}”` : '',
    person: text(outputs['decidedBy']) || undefined,
  };
}

/** What a step that holds the run up waits for. */
function waitResult(outputs: Values): StepResult | null {
  if (outputs['waitingFor'] === 'approval') {
    const role = outputs['approverType'] === 'role' ? text(outputs['approver']) : '';
    return {
      label: 'Waits for a decision',
      tone: 'warn',
      detail: role ? `Somebody with the role ${roleLabel(role)} decides.` : '',
      person: role ? undefined : text(outputs['approver']) || undefined,
      inbox: true,
    };
  }
  const until = formatDateTime(text(outputs['resumeAt']));
  return until ? { label: `Waits until ${until}`, tone: 'warn', detail: '' } : null;
}

const DID: Readonly<Record<string, string>> = {
  create_record: 'Created',
  create_task: 'Created',
  create_invoice: 'Created',
  record_payment: 'Recorded',
  update_record: 'Changed',
  assign_task: 'Assigned',
  complete_task: 'Completed',
  find_record: 'Found',
  record_action: 'Done',
};

function foundResult(outputs: Values, params: Values): StepResult | null {
  const total = finiteNumber(outputs['total']);
  if (total === null) return null;
  const type = text(params['entityType']);
  const noun = type ? entityNoun(type) : 'record';
  return total === 0
    ? { label: `Found no ${pluralNoun(noun)}`, tone: 'default', detail: '' }
    : { label: `Found ${countOf(total, noun)}`, tone: 'default', detail: '' };
}

function actionResult({ data, record: ran }: RunStep, known: Known): StepResult | null {
  const outputs = ran?.outputs ?? {};
  const params = data.params ?? {};
  switch (data.actionType) {
    case 'business_rule':
      return ruleResult(outputs, params, known);
    case 'decision_table':
      return tableResult(outputs, params, known);
    case 'request_approval':
      return approvalResult(outputs);
    case 'notify': {
      const told = finiteNumber(outputs['recipients']);
      return {
        label: `Told ${countOf(told ?? 1, 'person', 'people')}`,
        tone: 'default',
        detail: '',
      };
    }
    case 'delete_record':
      return outputs['deleted'] === true
        ? { label: `Deleted ${aRecord(text(params['entityType']))}`, tone: 'default', detail: '' }
        : null;
    case 'ai_classify': {
      const category = text(outputs['category']);
      return category
        ? { label: category, tone: 'accent', detail: '' }
        : { label: 'No category fits', tone: 'default', detail: '' };
    }
    case 'http_request': {
      const status = finiteNumber(outputs['status']);
      if (status === null) return null;
      return outputs['ok'] === false
        ? { label: `Answered with an error (${status})`, tone: 'warn', detail: '' }
        : { label: 'Answered', tone: 'default', detail: '' };
    }
    case 'find_record':
      if (!('record' in outputs)) return foundResult(outputs, params);
      break;
    default:
  }
  const type = answeredRecordType(data);
  const row = record(outputs['record']);
  const id = text(row['id']);
  const did = DID[data.actionType ?? ''];
  if (!type || !id || !did) return null;
  return {
    label: did,
    tone: 'default',
    detail: '',
    about: { type, id, name: pickRecordLabel({ ...row, id }) },
  };
}

/** What the step decided or did; null for one that has nothing to say, or has not run. */
export function stepResult(step: RunStep, known: Known): StepResult | null {
  const { kind, data, record: ran } = step;
  const outputs = ran?.outputs;
  if (!ran || !outputs) return null;
  if (ran.status === 'waiting') return waitResult(outputs);
  if (ran.status !== 'completed') return null;
  switch (kind) {
    case 'condition': {
      const yes = outputs['result'];
      return typeof yes === 'boolean'
        ? {
            label: yes ? 'Yes' : 'No',
            tone: yes ? 'good' : 'default',
            detail: stepSummary(kind, data),
          }
        : null;
    }
    case 'branch': {
      const taken = exitsOf(kind, data).ports.find(({ id }) => id in outputs);
      const read = ran.inputs?.['selector'];
      return taken
        ? {
            label: taken.label,
            tone: 'accent',
            detail: says(read)
              ? `${stepSummary(kind, data)}: ${valueWords(readStepValue(read) ?? undefined)}`
              : stepSummary(kind, data),
          }
        : null;
    }
    case 'action':
      return actionResult(step, known);
    default:
      return null;
  }
}
