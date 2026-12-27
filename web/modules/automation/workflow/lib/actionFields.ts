import { sameRecordType } from '@erp/components/automationIndex';
import {
  fieldApplies,
  getAction,
  isUnset,
  type ActionDefinition,
  type ActionField,
} from './actions';
import type { CatalogLifecycleAction } from './automationCatalog';
import type { WorkflowNode } from './types';

type Params = Readonly<Record<string, unknown>>;
type Lifecycles = readonly CatalogLifecycleAction[] | undefined;

/**
 * The fields an action asks for with these settings. Approving, posting or
 * voiding a record asks for a reason only when the app takes one, and always
 * when the app refuses to go on without it.
 */
export function shownFields(
  action: ActionDefinition,
  params: Params,
  lifecycles: Lifecycles,
): readonly ActionField[] {
  const chosen =
    action.id === 'record_action'
      ? lifecycles?.find(
          (known) =>
            known.action === params['action'] &&
            sameRecordType(known.entityType, String(params['entityType'] ?? '')),
        )
      : undefined;
  return action.fields.flatMap((field) => {
    if (!fieldApplies(field, params)) return [];
    if (field.name !== 'reason' || !chosen) return [field];
    if (chosen.reason === 'required') return [{ ...field, required: true }];
    return chosen.reason || !isUnset(params['reason']) ? [field] : [];
  });
}

/**
 * Settings a step needs because of what else is chosen in it, by step. The
 * server only notices them when the step runs.
 */
export function unfinishedSettings(
  nodes: readonly WorkflowNode[],
  lifecycles: Lifecycles,
): readonly { readonly nodeId: string; readonly field: string }[] {
  return nodes.flatMap((step) => {
    const action = getAction(step.data.actionType);
    if (!action) return [];
    const params = step.data.params ?? {};
    const always = new Set(
      action.fields.filter((field) => field.required && !field.appliesWhen).map(({ name }) => name),
    );
    return shownFields(action, params, lifecycles)
      .filter(({ name, required }) => required && !always.has(name) && isUnset(params[name]))
      .map(({ name }) => ({ nodeId: step.id, field: name }));
  });
}
