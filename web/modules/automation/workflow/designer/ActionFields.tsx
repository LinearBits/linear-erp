import { Field, TextInput } from '@linearbits/sdk/ui';
import {
  ACTION_GROUPS,
  getAction,
  paramsAfterSwitch,
  WORKFLOW_ACTIONS,
  type ActionDefinition,
  type ActionField,
} from '../lib/actions';
import { shownFields } from '../lib/actionFields';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { KIND_TITLES } from '../lib/graph';
import type { FieldChoice } from '../lib/recordFields';
import { isValueSet, readStepValue, writeStepValue } from '../lib/stepValues';
import type { WorkflowNodeData } from '../lib/types';
import { valueChoices, type ReadableValues } from '../lib/valueChoices';
import { DecisionTablePicker } from './DecisionTablePicker';
import { EdgeFunctionPicker } from './EdgeFunctionPicker';
import { EntityTypePicker, type EntityCapability } from './EntityTypePicker';
import { SELECT_CLS, type Patch } from './fieldKit';
import { LifecycleActionPicker } from './LifecycleActionPicker';
import { ObjectField } from './ObjectField';
import { RecordValuesField } from './RecordValuesField';
import { RoleField } from './RoleField';
import { RulePicker } from './RulePicker';
import { useStepScope } from './stepScope';
import { TextWithFields } from './TextWithFields';
import { ValueField, type ValueTarget } from './ValueField';

const CAPABILITIES: Readonly<Record<string, EntityCapability>> = {
  create_record: 'create',
  update_record: 'update',
  delete_record: 'delete',
  record_action: 'action',
};

const typeOf = (action: ActionDefinition, params: Readonly<Record<string, unknown>>): string => {
  const chosen = action.fixedInputs?.['entityType'] ?? params['entityType'];
  return typeof chosen === 'string' ? chosen.trim() : '';
};

/** The record a step most likely means: the one the run is about, or the only one of that kind it names. */
function likelyRecord(entityType: string, scope: ReadableValues): string {
  const choices = valueChoices(scope, { kind: 'record', record: entityType });
  const itself = choices.find((choice) => choice.value === '{{entity.id}}');
  return itself?.value ?? (choices.length === 1 ? (choices[0]?.value ?? '') : '');
}

/** The names a rule or a decision table asks for. */
function useAskedFor(
  action: ActionDefinition,
  params: Readonly<Record<string, unknown>>,
): readonly FieldChoice[] {
  const catalog = useAutomationCatalog();
  if (action.id === 'business_rule')
    return catalog.data?.rules.find(({ key }) => key === params['ruleKey'])?.asks ?? [];
  if (action.id !== 'decision_table') return [];
  const table = catalog.data?.decisionTables.find(({ id }) => id === params['tableId']);
  return (table?.inputs ?? []).map(({ field, name }) => ({ name: field, label: name || field }));
}

interface FieldInputProps {
  readonly field: ActionField;
  readonly action: ActionDefinition;
  readonly params: Readonly<Record<string, unknown>>;
  readonly stepId?: string | undefined;
  readonly onValue: (value: unknown) => void;
}

/** A value of the step that can be typed, chosen, or read from the record. */
function ParamValue({
  field: f,
  params,
  target,
  onValue,
}: Pick<FieldInputProps, 'field' | 'params' | 'onValue'> & { readonly target: ValueTarget }) {
  return (
    <ValueField
      name={f.name}
      target={target}
      required={Boolean(f.required)}
      hint={f.hint}
      value={params[f.name] === '' ? undefined : (readStepValue(params[f.name]) ?? undefined)}
      onChange={(value) => onValue(isValueSet(value) ? writeStepValue(value) : '')}
    />
  );
}

function ActionFieldInput({ field: f, action, params, stepId, onValue }: FieldInputProps) {
  const required = Boolean(f.required);
  const value = params[f.name];
  const text = value === undefined || value === null ? '' : String(value);
  const entityType = typeOf(action, params);
  const asked = useAskedFor(action, params);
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
        />
      );
    case 'edgeFunction':
      return (
        <EdgeFunctionPicker label={f.label} required={required} value={value} onValue={onValue} />
      );
    case 'entityType':
      return (
        <EntityTypePicker
          label={f.label}
          required={required}
          value={value}
          capability={CAPABILITIES[action.id] ?? 'read'}
          onValue={onValue}
        />
      );
    case 'lifecycleAction':
      return (
        <LifecycleActionPicker
          label={f.label}
          required={required}
          entityType={entityType}
          value={value}
          onValue={onValue}
        />
      );
    case 'record':
      return entityType ? (
        <ParamValue
          field={f}
          params={params}
          target={{ label: f.label, kind: 'record', record: entityType }}
          onValue={onValue}
        />
      ) : null;
    case 'person':
      return (
        <ParamValue
          field={f}
          params={params}
          target={{ label: f.label, kind: 'record', record: 'User' }}
          onValue={onValue}
        />
      );
    case 'date':
      return (
        <ParamValue
          field={f}
          params={params}
          target={{ label: f.label, kind: 'date' }}
          onValue={onValue}
        />
      );
    case 'role':
      return (
        <RoleField
          label={f.label}
          required={required}
          hint={f.hint}
          value={text}
          options={f.options ?? []}
          onValue={onValue}
        />
      );
    case 'recordValues':
      return (
        <RecordValuesField
          label={f.label}
          required={required}
          value={value}
          entityType={entityType}
          use={f.use ?? 'update'}
          groups={f.groups}
          placeholder={f.placeholder}
          onValue={onValue}
        />
      );
    case 'object':
      return (
        <ObjectField
          label={f.label}
          required={required && !f.hint}
          value={value}
          fields={asked}
          groups={f.groups}
          loose
          object={Boolean(f.object)}
          emptyHint={f.hint}
          placeholder={f.placeholder}
          onValue={onValue}
        />
      );
    case 'select':
      return (
        <Field label={f.label} required={required} hint={f.hint}>
          <select className={SELECT_CLS} value={text} onChange={(e) => onValue(e.target.value)}>
            {!f.required && <option value="">Not set</option>}
            {text !== '' && !f.options?.some((o) => o.value === text) && (
              <option value={text}>{text}</option>
            )}
            {f.options?.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </Field>
      );
    case 'number':
      return (
        <Field label={f.label} required={required} hint={f.hint}>
          <TextInput
            inputMode="decimal"
            value={text}
            placeholder={f.placeholder}
            onChange={(e) => onValue(e.target.value)}
          />
        </Field>
      );
    case 'multiline':
    case 'text':
      return (
        <TextWithFields
          label={f.label}
          required={required}
          hint={f.hint}
          rows={f.kind === 'multiline' ? 3 : 1}
          value={text}
          placeholder={f.placeholder}
          onChange={onValue}
        />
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
  const scope = useStepScope();
  const action = getAction(data.actionType);
  const params = data.params ?? {};
  const lifecycles = useAutomationCatalog().data?.actions;
  const switchTo = (id: string) => {
    const next = getAction(id);
    if (!next) return;
    const defaultTitle =
      !data.title.trim() || data.title === KIND_TITLES.action || data.title === action?.label;
    const kept = paramsAfterSwitch(next, params);
    const fixedType = next.fixedInputs?.['entityType'];
    onChange({
      actionType: next.id,
      params:
        fixedType && kept['entityId'] === '{{entity.id}}'
          ? { ...kept, entityId: likelyRecord(fixedType, scope) }
          : kept,
      ...(defaultTitle ? { title: next.label } : {}),
    });
  };
  const setParam = (f: ActionField, value: unknown) => {
    const next = { ...params, [f.name]: value };
    if (f.name === 'entityType' && action && typeof value === 'string') {
      // The record and the action belong to the kind of record that was chosen before.
      if (action.fields.some(({ name }) => name === 'action')) next['action'] = '';
      if (action.fields.some(({ name, required }) => name === 'entityId' && required))
        next['entityId'] = likelyRecord(value, scope);
    }
    onChange({ params: next });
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
      {action &&
        shownFields(action, params, lifecycles).map((f) => (
          <ActionFieldInput
            key={`${action.id}:${f.name}`}
            field={f}
            action={action}
            params={params}
            stepId={stepId}
            onValue={(value) => setParam(f, value)}
          />
        ))}
    </>
  );
}
