import type { ReactNode } from 'react';
import { chromeText, cn, Field, TextArea, TextInput } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { delayMilliseconds, MAX_RETRIES } from '../lib/stepKinds';
import { pathText } from '../lib/stepValues';
import { DELAY_UNIT_LABELS } from '../lib/stepWords';
import { DELAY_UNITS, type WorkflowNode, type WorkflowNodeData } from '../lib/types';
import { ActionFields } from './ActionFields';
import { BranchFields } from './BranchFields';
import type { CalledWorkflow } from './CalledStart';
import { ConditionFields } from './ConditionFields';
import { SELECT_CLS, type Patch } from './fieldKit';
import { LogicStep } from './LogicStep';
import { StartFields } from './StartFields';
import { useStepScope } from './stepScope';
import { CodeWithFields, TextWithFields } from './TextWithFields';
import { useSettingsFocus } from './useSettingsFocus';

/** A titled group of settings in the inspector, under a hairline. */
export function InspectorSection({
  title,
  children,
}: {
  readonly title: string;
  readonly children: ReactNode;
}) {
  return (
    <section className="flex flex-col gap-3 border-t border-edge pt-3">
      <h3 className={cn(chromeText.xs, 'font-medium tracking-wide text-ink3 uppercase')}>
        {title}
      </h3>
      {children}
    </section>
  );
}

function RunSettings({
  data,
  onChange,
}: {
  readonly data: WorkflowNodeData;
  readonly onChange: Patch;
}) {
  return (
    <InspectorSection title="If it fails">
      <div className="grid grid-cols-2 gap-2">
        <Field label="Retries">
          <select
            className={SELECT_CLS}
            value={String(data.retries ?? 0)}
            onChange={(e) => onChange({ retries: Number(e.target.value) || undefined })}
          >
            {Array.from({ length: MAX_RETRIES + 1 }, (_, n) => (
              <option key={n} value={n}>
                {n === 0 ? 'None' : countOf(n, 'time')}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Then">
          <select
            className={SELECT_CLS}
            value={data.onError ?? 'stop'}
            onChange={(e) =>
              onChange({ onError: e.target.value === 'errorPath' ? 'errorPath' : undefined })
            }
          >
            <option value="stop">Stop the run</option>
            <option value="errorPath">Go on with “If it fails”</option>
          </select>
        </Field>
      </div>
    </InspectorSection>
  );
}

/** The record as a script reads it; an expression reads each field by its own name. */
const scriptName = (language: WorkflowNodeData['scriptLanguage'], name: string) =>
  language === 'expression' ? pathText(name) : `$input.${pathText(name)}`;

function ScriptFields({
  data,
  onChange,
}: {
  readonly data: WorkflowNodeData;
  readonly onChange: Patch;
}) {
  const { fields } = useStepScope();
  const language = data.scriptLanguage ?? 'js';
  return (
    <>
      <Field label="Language">
        <select
          className={SELECT_CLS}
          value={language}
          onChange={(e) =>
            onChange({ scriptLanguage: e.target.value === 'expression' ? 'expression' : 'js' })
          }
        >
          <option value="js">JavaScript</option>
          <option value="expression">Expression</option>
        </select>
      </Field>
      <CodeWithFields
        label="Code"
        rows={8}
        hint={
          language === 'expression'
            ? 'The fields of the record by their stored names, such as total * 0.1. Later steps read what it comes to.'
            : 'The record is $input. Return what later steps need, such as return $input.total * 0.1;'
        }
        value={data.scriptCode ?? ''}
        choices={fields.map(({ name, label }) => ({
          value: scriptName(language, name),
          label,
          note: name,
        }))}
        onChange={(scriptCode) => onChange({ scriptCode })}
      />
      <RunSettings data={data} onChange={onChange} />
    </>
  );
}

export interface KindFieldsProps {
  readonly node: WorkflowNode;
  readonly onChange: Patch;
  /** The kind of record a workflow started by hand is for. */
  readonly manualRecordType: string;
  readonly onManualRecordType: (entityType: string) => void;
  /** Adds the step that looks up the record a person starts it for; absent once one does. */
  readonly onLookUp?: (() => void) | undefined;
  /** Puts an action in the place of a step no editor covers. */
  readonly onReplace?: (() => void) | undefined;
  /** The stored workflow, for a start by another system. */
  readonly called?: CalledWorkflow | undefined;
}

function SettingsOfKind({
  node,
  onChange,
  manualRecordType,
  onManualRecordType,
  onLookUp,
  onReplace,
  called,
}: KindFieldsProps) {
  const { data } = node;
  switch (node.type) {
    case 'trigger':
      return (
        <StartFields
          start={data}
          onStart={onChange}
          manualRecordType={manualRecordType}
          onManualRecordType={onManualRecordType}
          onLookUp={onLookUp}
          called={called && { ...called, stepId: node.id }}
        />
      );
    case 'condition':
      return <ConditionFields data={data} onChange={onChange} />;
    case 'branch':
      return <BranchFields data={data} onChange={onChange} />;
    case 'action':
      return (
        <>
          <ActionFields data={data} stepId={node.id} onChange={onChange} />
          <RunSettings data={data} onChange={onChange} />
        </>
      );
    case 'delay':
      return (
        <div className="grid grid-cols-[1fr_auto] gap-2">
          <Field
            label="Wait"
            error={delayMilliseconds(data) === null ? 'Enter a positive number' : undefined}
          >
            <TextInput
              inputMode="decimal"
              value={String(data.delayAmount ?? '')}
              onChange={(e) => onChange({ delayAmount: e.target.value })}
            />
          </Field>
          <Field label="Unit">
            <select
              className={SELECT_CLS}
              value={data.delayUnit ?? 's'}
              onChange={(e) =>
                onChange({ delayUnit: DELAY_UNITS.find((u) => u === e.target.value) ?? 's' })
              }
            >
              {DELAY_UNITS.map((unit) => (
                <option key={unit} value={unit}>
                  {DELAY_UNIT_LABELS[unit]}
                </option>
              ))}
            </select>
          </Field>
        </div>
      );
    case 'script':
      return <ScriptFields data={data} onChange={onChange} />;
    case 'output':
      return (
        <TextWithFields
          label="Result"
          hint="What the run ends with, shown in its history: a text, or a JSON object."
          rows={4}
          value={data.result ?? ''}
          onChange={(result) => onChange({ result })}
        />
      );
    case 'note':
      return (
        <Field label="Note">
          <TextArea
            rows={6}
            value={data.text ?? ''}
            onChange={(e) => onChange({ text: e.target.value })}
          />
        </Field>
      );
    default:
      return <LogicStep data={data} onReplace={onReplace} />;
  }
}

/** The settings particular to a step's kind, written straight into its node data. */
export function KindFields(props: KindFieldsProps) {
  const settings = useSettingsFocus();
  return (
    <div ref={settings} className="flex min-w-0 flex-col gap-3">
      <SettingsOfKind {...props} />
    </div>
  );
}
