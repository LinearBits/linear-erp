import { ruleName } from '@erp/components/automationWords';
import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun, humanize } from '@erp/kit/entity';
import { getAction, hasTemplate, isObjectField, isUnset, type ActionDefinition } from './actions';
import { conditionWords } from './conditions';
import { aRecord } from './recordFields';
import { BUILT_IN_ROLES, roleCode } from './ruleRoles';
import { startWords } from './startEvents';
import { delayMilliseconds, DEFAULT_BRANCH_SELECTOR, parseDelayNumber } from './stepKinds';
import { readStepValue, valueWords } from './stepValues';
import type { DelayUnit, WorkflowNodeData, WorkflowNodeKind } from './types';
import { plainText } from './valueChoices';
import { plural } from '@/lib/utils/plural';

export const DELAY_UNIT_LABELS: Readonly<Record<DelayUnit, string>> = {
  ms: 'milliseconds',
  s: 'seconds',
  m: 'minutes',
  h: 'hours',
  d: 'days',
};

const NOT_SET_UP = 'Not set up yet';

const words = (value: unknown): string => (isUnset(value) ? '' : plainText(String(value)));

/** Who a notification or an approval goes to; empty when nobody is named. */
function recipientWords(role: unknown, person: unknown): string {
  if (typeof role === 'string' && role.trim() && !hasTemplate(role)) {
    const known = BUILT_IN_ROLES.find(({ value }) => value === roleCode(role));
    return known ? ` to every ${known.label.toLowerCase()}` : ' to a role your company made';
  }
  return isUnset(person) ? '' : ' to one person';
}

function actionWords(action: ActionDefinition, params: Readonly<Record<string, unknown>>): string {
  const chosen = action.fixedInputs?.['entityType'] ?? params['entityType'];
  const entity = typeof chosen === 'string' ? chosen.trim() : '';
  const title = words(params['title']);
  switch (action.id) {
    case 'notify':
      return title ? `“${title}”${recipientWords(params['role'], params['userId'])}` : NOT_SET_UP;
    case 'request_approval':
      return title
        ? `“${title}”${recipientWords(params['approverRole'], params['approverUserId'])}`
        : NOT_SET_UP;
    case 'create_record':
    case 'create_invoice':
    case 'record_payment':
      return entity ? `Creates ${aRecord(entity)}` : NOT_SET_UP;
    case 'update_record':
    case 'assign_task':
      return entity ? `Changes ${aRecord(entity)}` : NOT_SET_UP;
    case 'delete_record':
      return entity ? `Deletes ${aRecord(entity)}` : NOT_SET_UP;
    case 'find_record':
      if (!entity) return NOT_SET_UP;
      return isUnset(params['entityId'])
        ? `Finds ${pluralNoun(entityNoun(entity))}`
        : `Finds ${aRecord(entity)}`;
    case 'record_action':
    case 'complete_task': {
      const lifecycle = action.fixedInputs?.['action'] ?? params['action'];
      return entity && typeof lifecycle === 'string' && lifecycle
        ? `${humanize(lifecycle)}: ${entityNoun(entity)}`
        : NOT_SET_UP;
    }
    case 'business_rule':
      return isUnset(params['ruleKey']) ? NOT_SET_UP : ruleName(String(params['ruleKey']));
    case 'decision_table':
      return isUnset(params['tableId']) ? NOT_SET_UP : 'Asks a decision table';
    case 'http_request':
      return isUnset(params['url'])
        ? NOT_SET_UP
        : `${words(params['method']) || 'POST'} ${words(params['url'])}`;
    case 'generate_report': {
      const report = action.fields.find((field) => field.name === 'reportType')?.options;
      return report?.find(({ value }) => value === params['reportType'])?.label ?? NOT_SET_UP;
    }
    default: {
      const first = action.fields.find(
        (field) => !isObjectField(field) && field.kind !== 'select' && !isUnset(params[field.name]),
      );
      return first ? words(params[first.name]) : NOT_SET_UP;
    }
  }
}

function branchWords(data: WorkflowNodeData): string {
  const value = readStepValue(data.selector?.trim() || DEFAULT_BRANCH_SELECTOR);
  return value && value.from !== 'template'
    ? `By ${valueWords(value).toLowerCase()}`
    : 'By a value';
}

/** One line under a step's name saying what it is set to do. */
export function stepSummary(kind: WorkflowNodeKind, data: WorkflowNodeData): string {
  switch (kind) {
    case 'trigger':
      return startWords(data);
    case 'condition':
      if (!data.conditions) return data.expression?.trim() || 'Add a condition';
      return data.conditions.lines.some((line) => line.field)
        ? conditionWords(data.conditions)
        : 'Add a condition';
    case 'branch':
      return branchWords(data);
    case 'action': {
      const action = getAction(data.actionType);
      return action ? actionWords(action, data.params ?? {}) : 'Choose an action';
    }
    case 'delay': {
      const amount = parseDelayNumber(data.delayAmount ?? '');
      const units = DELAY_UNIT_LABELS[data.delayUnit ?? 's'];
      return amount !== null && delayMilliseconds(data) !== null
        ? `Wait ${amount} ${plural(amount, units.slice(0, -1), units)}`
        : 'Set how long to wait';
    }
    case 'script': {
      const firstLine = data.scriptCode?.trim().split('\n')[0] ?? '';
      return (
        firstLine || (data.scriptLanguage === 'expression' ? 'Empty expression' : 'Empty script')
      );
    }
    case 'output':
      return data.result?.trim() ? `Returns ${plainText(data.result)}` : 'Ends the run';
    case 'logic':
      return 'Runs as it was set up';
    case 'note':
      return data.text ?? '';
  }
}
