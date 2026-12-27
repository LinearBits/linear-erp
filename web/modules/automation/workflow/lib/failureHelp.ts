import { humanize } from '@erp/kit/entity';
import { countOf, formatCount, formatList } from '@erp/kit/format';
import { getAction } from './actions';
import { fieldText } from './recordFields';
import { formatDuration } from './runTimeline';
import type { RunStepRecord, StepWarning } from './runs';
import { settingLabel } from './settingLabels';
import { finiteNumber, text } from './value';
import { plainText } from './valueChoices';

/** Why a step failed and what to do about it, in words. */
export interface FailureHelp {
  readonly why: string;
  readonly next: string;
  /** The step itself has to change before another run can work. */
  readonly inStep: boolean;
}

/** What a step got through: a field it read was not there, so something was left blank. */
export function warningWords({ code, input, read }: StepWarning, actionType?: string): string {
  if (code !== 'missing_field') return humanize(code || 'warning');
  const field = plainText(`{{${read}}}`);
  const where = settingLabel(actionType, input);
  return `${field.startsWith('‹') ? field : 'Something it reads'} was not there, so ${
    where ? `“${where}” was` : 'it was'
  } left blank there.`;
}

const count = (params: RunStepRecord['errorParams'], name: string): number =>
  finiteNumber(params[name]) ?? 0;

const lasting = (params: RunStepRecord['errorParams']): string => {
  const limit = formatDuration(finiteNumber(params['timeoutMs']));
  return limit ? ` than the ${limit} it may take` : ' than it may';
};

const LOOK_FIRST =
  'See whether it had done its work before you retry: whether the message was sent or the record changed.';

const emptySetting = (field: string): FailureHelp => ({
  why: field ? `“${field}” was empty.` : 'Something it needs was empty.',
  next: 'Fill it in, in the step. When it comes from the record, fill it in on the record.',
  inStep: true,
});

/** The setting an action itself refused to work without: "approverRole is required: name the role". */
function refusedWithout(error: string, actionType: string | undefined): string | undefined {
  const input = /^(\w+) is required\b/.exec(error)?.[1];
  return getAction(actionType)?.fields.find(({ name }) => name === input)?.label;
}

/** The fields a search of records was refused by, as people know them. */
const notSearchable = (error: string): readonly string[] =>
  /unindexed or unsupported filter field\(s\) for "[^"]*": (.+)$/
    .exec(error)?.[1]
    ?.split(', ')
    .map((name) => `“${fieldText(name)}”`) ?? [];

/** What a failed step's record says; `actionType` names the fields of its action. */
export function failureHelp(
  { error, errorCode, errorParams }: RunStepRecord,
  actionType: string | undefined,
): FailureHelp {
  const field = settingLabel(actionType, text(errorParams['input']));
  switch (errorCode) {
    case 'required_input_missing':
      return emptySetting(field);
    case 'expression_failed':
      return {
        why: 'A value or a calculation in it could not be worked out.',
        next: 'Open the step and check the values it uses.',
        inStep: true,
      };
    case 'items_not_a_list':
      return {
        why: 'It does its work once for each item of a list, and was given something else.',
        next: 'Choose a list for it, such as the records an earlier step found.',
        inStep: true,
      };
    case 'too_many_items':
      return {
        why: `It was given ${countOf(count(errorParams, 'items'), 'item')}; at most ${formatCount(count(errorParams, 'max'))} go through one step.`,
        next: 'Find fewer records at once, for example only those of today.',
        inStep: true,
      };
    case 'items_failed':
      return {
        why: `${formatCount(count(errorParams, 'failed'))} of ${countOf(count(errorParams, 'total'), 'item')} failed.`,
        next: 'Correct what the message names. A retry goes through all of them again, also those that worked.',
        inStep: false,
      };
    case 'input_conflict':
      return {
        why: 'Two steps before it both gave it a value for the same field.',
        next: 'Connect only one of them to this step.',
        inStep: true,
      };
    case 'invalid_node_settings':
    case 'invalid_output':
    case 'unknown_node_type':
    case 'wait_outside_process':
      return {
        why: 'It is set up in a way that cannot run.',
        next: 'Open the step, and replace it with an action from the list when its settings do not help.',
        inStep: true,
      };
    case 'node_timeout':
      return {
        why: `It took longer${lasting(errorParams)}.`,
        next: `${LOOK_FIRST} When it happens again, let the step do less at once.`,
        inStep: false,
      };
    case 'run_timeout':
      return {
        why: `The whole run took longer${lasting(errorParams)}.`,
        next: `${LOOK_FIRST} When it happens again, split the workflow in two.`,
        inStep: false,
      };
    case 'run_cancelled':
      return {
        why: 'Somebody stopped the run while this step was working.',
        next: LOOK_FIRST,
        inStep: false,
      };
    case 'run_interrupted':
      return {
        why: 'The server stopped while this step was working.',
        next: LOOK_FIRST,
        inStep: false,
      };
    case 'node_panicked':
      return {
        why: 'Something went wrong inside the ERP.',
        next: 'Retry it. When it fails again, send the address of this page to whoever looks after your ERP.',
        inStep: false,
      };
    default: {
      const empty = refusedWithout(error, actionType);
      if (empty) return emptySetting(empty);
      const refused = notSearchable(error);
      if (refused.length > 0)
        return {
          why: `Records cannot be searched by ${formatList(refused)}.`,
          next: 'Search by another field, such as the status, and leave the rest to a condition after it.',
          inStep: true,
        };
      return {
        why: error || 'It did not say why.',
        next: 'Correct what the message names, on the record or in the step, then retry.',
        inStep: false,
      };
    }
  }
}
