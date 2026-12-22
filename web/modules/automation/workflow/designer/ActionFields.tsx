import { Field, Hint, TextArea, TextInput } from '@linearbits/sdk/ui';
import {
  ACTION_GROUPS,
  fieldApplies,
  getAction,
  hasTemplate,
  paramsAfterSwitch,
  WORKFLOW_ACTIONS,
  type ActionField,
} from '../lib/actions';
import { KIND_TITLES } from '../lib/graph';
import type { WorkflowNodeData } from '../lib/types';
import { DecisionTablePicker } from './DecisionTablePicker';
import { EdgeFunctionPicker } from './EdgeFunctionPicker';
import { EntityTypePicker, type EntityCapability } from './EntityTypePicker';
import { MONO_CLS, SELECT_CLS, type Patch } from './fieldKit';
import { LifecycleActionPicker } from './LifecycleActionPicker';
import { RulePicker } from './RulePicker';

function jsonText(value: unknown): string {
  if (value === undefined || value === null) return '';
  return typeof value === 'string' ? value : JSON.stringify(value, null, 2);
}

function jsonProblem(f: ActionField, value: unknown): string | undefined {
  if (typeof value !== 'string' || !value.trim() || hasTemplate(value)) return undefined;
  try {
    const parsed = JSON.parse(value) as unknown;
    if (f.object && (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)))
      return 'Enter a JSON object';
    return undefined;
  } catch {
    return 'Not valid JSON yet';
  }
}

function entityCapability(actionId: string | undefined): EntityCapability {
  switch (actionId) {
    case 'create_record':
      return 'create';
    case 'update_record':
      return 'update';
    case 'delete_record':
      return 'delete';
    case 'record_action':
      return 'action';
    default:
      return 'read';
  }
}

function ActionFieldInput({
  field: f,
  value,
  stepId,
  actionId,
  entityType,
  onValue,
  onFillSample,
}: {
  readonly field: ActionField;
  readonly value: unknown;
  readonly stepId?: string | undefined;
  readonly actionId?: string | undefined;
  readonly entityType?: string | undefined;
  readonly onValue: (value: unknown) => void;
  readonly onFillSample?: ((sample: Record<string, unknown>) => void) | undefined;
}) {
  const required = Boolean(f.required);
  const textValue = value === undefined || value === null ? '' : String(value);
  switch (f.kind) {
    case 'rule':
      return (
        <RulePicker
          label={f.label}
          required={required}
          value={value}
          stepId={stepId}
          onValue={onValue}
        />
      );
    case 'decisionTable':
      return (
        <DecisionTablePicker
          label={f.label}
          required={required}
          value={value}
          stepId={stepId}
          onValue={onValue}
          onFillSample={onFillSample}
        />
      );
    case 'edgeFunction':
      return (
        <EdgeFunctionPicker
          label={f.label}
          required={required}
          value={value}
          stepId={stepId}
          onValue={onValue}
        />
      );
    case 'entityType':
      return (
        <EntityTypePicker
          label={f.label}
          required={required}
          value={value}
          capability={entityCapability(actionId)}
          placeholder={f.placeholder}
          onValue={onValue}
        />
      );
    case 'lifecycleAction':
      return (
        <LifecycleActionPicker
          label={f.label}
          required={required}
          entityType={entityType ?? ''}
          value={value}
          onValue={onValue}
        />
      );
    case 'select':
      return (
        <Field label={f.label} required={required}>
          <select
            className={SELECT_CLS}
            value={textValue}
            onChange={(e) => onValue(e.target.value)}
          >
            {!f.required && <option value="">—</option>}
            {f.options?.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </Field>
      );
    case 'multiline':
      return (
        <Field label={f.label} required={required}>
          <TextArea
            rows={3}
            value={textValue}
            placeholder={f.placeholder}
            onChange={(e) => onValue(e.target.value)}
          />
        </Field>
      );
    case 'json':
      return (
        <Field label={f.label} required={required} error={jsonProblem(f, value)}>
          <TextArea
            rows={4}
            spellCheck={false}
            className={MONO_CLS}
            value={jsonText(value)}
            placeholder={f.placeholder}
            onChange={(e) => onValue(e.target.value)}
          />
        </Field>
      );
    case 'number':
      return (
        <Field label={f.label} required={required}>
          <TextInput
            inputMode="decimal"
            value={textValue}
            placeholder={f.placeholder}
            onChange={(e) => onValue(e.target.value)}
          />
        </Field>
      );
    default:
      return (
        <Field label={f.label} required={required}>
          <TextInput
            value={textValue}
            placeholder={f.placeholder}
            onChange={(e) => onValue(e.target.value)}
          />
        </Field>
      );
  }
}

/** An action step: which action, then that action's own fields. */
export function ActionFields({
  data,
  stepId,
  onChange,
}: {
  readonly data: WorkflowNodeData;
  readonly stepId?: string | undefined;
  readonly onChange: Patch;
}) {
  const action = getAction(data.actionType);
  const params = data.params ?? {};
  const switchTo = (id: string) => {
    const next = getAction(id);
    if (!next) return;
    const defaultTitle =
      !data.title.trim() || data.title === KIND_TITLES.action || data.title === action?.label;
    onChange({
      actionType: next.id,
      params: paramsAfterSwitch(next, params),
      ...(defaultTitle ? { title: next.label } : {}),
    });
  };
  return (
    <>
      <Field label="Action">
        <select
          className={SELECT_CLS}
          value={action?.id ?? ''}
          onChange={(e) => switchTo(e.target.value)}
        >
          {!action && <option value="">Choose an action</option>}
          {ACTION_GROUPS.map((group) => (
            <optgroup key={group} label={group}>
              {WORKFLOW_ACTIONS.filter((a) => a.group === group).map((a) => (
                <option key={a.id} value={a.id}>
                  {a.label}
                </option>
              ))}
            </optgroup>
          ))}
        </select>
      </Field>
      {action?.fields
        .filter((f) => fieldApplies(f, params))
        .map((f) => (
          <ActionFieldInput
            key={f.name}
            field={f}
            value={params[f.name]}
            stepId={stepId}
            actionId={action.id}
            entityType={typeof params['entityType'] === 'string' ? params['entityType'] : ''}
            onValue={(value) => {
              if (f.name === 'entityType' && action.id === 'record_action') {
                onChange({ params: { ...params, entityType: value, action: '' } });
                return;
              }
              onChange({ params: { ...params, [f.name]: value } });
            }}
            onFillSample={
              f.kind === 'decisionTable'
                ? (sample) => onChange({ params: { ...params, input: sample } })
                : undefined
            }
          />
        ))}
      {action && (
        <Hint>
          Text fields take {'{{templates}}'}, such as {'{{entity.name}}'}, filled in when the step
          runs.
        </Hint>
      )}
    </>
  );
}
