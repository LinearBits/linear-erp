import { entityNoun, humanize } from '@erp/kit/entity';
import { getAction } from './actions';

/** The settings of the steps that are no action. */
const SETTINGS = new Map([
  ['eventName', 'What happens'],
  ['entityType', 'Kind of record'],
  ['cel_expression', 'Condition as text'],
  ['selector', 'Decide by'],
  ['value', 'Decide by'],
  ['result', 'Result'],
  ['code', 'Code'],
  ['expression', 'Code'],
  ['delayMs', 'Wait'],
  ['scheduleExpression', 'Cron schedule'],
  ['timezone', 'Time zone'],
]);

/** What the designer calls a setting of a step; `actionType` names the action when it is one. */
export const settingLabel = (actionType: unknown, name: string): string =>
  getAction(actionType)?.fields.find((field) => field.name === name)?.label ??
  SETTINGS.get(name) ??
  humanize(entityNoun(name));
