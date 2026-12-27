import { useMemo } from 'react';
import { ListPlusIcon, PlusIcon } from 'lucide-react';
import { Btn, cn, Field, Hint, RADIUS_CTRL, TextInput } from '@linearbits/sdk/ui';
import { RefPicker } from '@erp/components/RefPicker';
import { nextCaseId } from '../lib/graph';
import { optionText, type FieldChoice } from '../lib/recordFields';
import { branchCaseLabel, DEFAULT_BRANCH_SELECTOR } from '../lib/stepKinds';
import { readStepValue } from '../lib/stepValues';
import type { BranchCase, WorkflowNodeData } from '../lib/types';
import { readField, referenceWords, valueChoices } from '../lib/valueChoices';
import { ChoicePicker } from '../components/ChoicePicker';
import { SELECT_CLS, type Patch } from './fieldKit';
import { RecordFieldsNotice } from './RecordFieldsNotice';
import { RemoveLine } from './RemoveLine';
import { useStepScope } from './stepScope';
import { useSettingsFocus } from './useSettingsFocus';

const YES_NO = ['true', 'false'];

/** What a case can be: the values of the field, when they are a fixed set. */
function caseOptions(field: FieldChoice | undefined): readonly string[] {
  return field?.kind === 'yes_no' ? YES_NO : (field?.options ?? []);
}

const caseText = (field: FieldChoice | undefined, value: string): string => {
  if (field?.kind === 'yes_no') return value === 'true' ? 'Yes' : value === 'false' ? 'No' : value;
  return optionText(value);
};

function CaseFields({
  branchCase,
  index,
  field,
  used,
  onChange,
  onRemove,
}: {
  readonly branchCase: BranchCase;
  readonly index: number;
  readonly field: FieldChoice | undefined;
  /** Values another case already takes. */
  readonly used: ReadonlySet<string>;
  readonly onChange: (patch: Partial<BranchCase>) => void;
  readonly onRemove: () => void;
}) {
  const match = branchCase.match ?? '';
  const name = branchCaseLabel(branchCase, index);
  const options = caseOptions(field);
  /** A case is named after its value until somebody gives it another name. */
  const setMatch = (next: string) => {
    const named = branchCase.label && branchCase.label !== caseText(field, match);
    onChange({ match: next, ...(named ? {} : { label: next && caseText(field, next) }) });
  };
  return (
    <li
      data-row-key={branchCase.id}
      className={cn(RADIUS_CTRL, 'flex flex-col gap-2 border border-edge bg-panel2 p-2')}
    >
      <div className="flex items-end gap-1">
        {options.length > 0 ? (
          <Field dense label="When it is" className="min-w-0 flex-1">
            <select
              className={SELECT_CLS}
              value={match}
              onChange={(event) => setMatch(event.target.value)}
            >
              <option value="">Choose</option>
              {match && !options.includes(match) && (
                <option value={match}>{caseText(field, match)}</option>
              )}
              {options
                .filter((option) => option === match || !used.has(option))
                .map((option) => (
                  <option key={option} value={option}>
                    {caseText(field, option)}
                  </option>
                ))}
            </select>
          </Field>
        ) : field?.kind === 'record' && field.record ? (
          <Field dense label="When it is" className="min-w-0 flex-1">
            <RefPicker
              entity={field.record === 'User' ? 'AssignableMember' : field.record}
              name={`case-${index + 1}`}
              label={`Value of case ${index + 1}`}
              value={match}
              allowCreate={false}
              onChange={(id) => onChange({ match: id })}
            />
          </Field>
        ) : (
          <Field dense label="When it is" className="min-w-0 flex-1">
            <TextInput value={match} onChange={(event) => setMatch(event.target.value)} />
          </Field>
        )}
        <RemoveLine label={`Remove ${name}`} className="mb-1" onRemove={onRemove} />
      </div>
      <Field dense label="Name of the exit">
        <TextInput
          value={branchCase.label}
          placeholder={name}
          onChange={(event) => onChange({ label: event.target.value })}
        />
      </Field>
    </li>
  );
}

/** A branch: the field it decides by, and one exit for each value. */
export function BranchFields({
  data,
  onChange,
}: {
  readonly data: WorkflowNodeData;
  readonly onChange: Patch;
}) {
  const scope = useStepScope();
  const caseList = useSettingsFocus();
  const cases = data.cases ?? [];
  const selector = data.selector?.trim() || DEFAULT_BRANCH_SELECTOR;
  const read = readStepValue(selector);
  const field = readField(read, scope);
  const choices = useMemo(
    () => valueChoices(scope).filter((choice) => choice.value !== '{{entity.id}}'),
    [scope],
  );
  const listed = choices.some((choice) => choice.value === selector);
  const isReference = read?.from === 'field' || read?.from === 'step';
  const options = caseOptions(field);
  const used = new Set(cases.map((branchCase) => branchCase.match ?? ''));
  const missing = options.filter((option) => !used.has(option));

  const add = (values: readonly string[]) => {
    const next = [...cases];
    for (const value of values)
      next.push({
        id: nextCaseId(next),
        label: value && caseText(field, value),
        match: value,
      });
    onChange({ cases: next });
  };
  const addMissing = () => {
    const filled = cases.filter((branchCase) => branchCase.match || branchCase.label);
    // The empty case a new branch starts with takes the first value.
    const free = cases.filter((branchCase) => !branchCase.match && !branchCase.label);
    const next: BranchCase[] = [...filled];
    missing.forEach((value, index) =>
      next.push({
        id: free[index]?.id ?? nextCaseId([...cases, ...next]),
        label: caseText(field, value),
        match: value,
      }),
    );
    onChange({ cases: next });
  };

  return (
    <>
      <RecordFieldsNotice />
      <Field
        label="Decide by"
        hint={
          listed || isReference
            ? undefined
            : 'Written as text. Choose a field to pick from its values below.'
        }
      >
        <ChoicePicker
          label="Decide by"
          placeholder="Choose a field"
          value={selector}
          unknownLabel={(read && referenceWords(read, scope)) || selector}
          choices={choices}
          onChange={(next) => onChange({ selector: next })}
          onType={(text) => onChange({ selector: text })}
          typeLabel={(text) => `Use as text: ${text}`}
        />
      </Field>
      <div ref={caseList} className="flex min-w-0 flex-col gap-3">
        <ul className="flex flex-col gap-2" aria-label="Cases">
          {cases.map((branchCase, index) => (
            <CaseFields
              key={branchCase.id}
              branchCase={branchCase}
              index={index}
              field={field}
              used={used}
              onChange={(patch) =>
                onChange({
                  cases: cases.map((other) =>
                    other.id === branchCase.id ? { ...other, ...patch } : other,
                  ),
                })
              }
              onRemove={() =>
                onChange({ cases: cases.filter((other) => other.id !== branchCase.id) })
              }
            />
          ))}
        </ul>
        <div className="flex flex-wrap gap-2">
          <Btn
            variant="ghost"
            icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
            onClick={() => add([''])}
          >
            Add case
          </Btn>
          {missing.length > 1 && (
            <Btn
              variant="ghost"
              icon={<ListPlusIcon aria-hidden="true" className="size-3.5" />}
              onClick={addMissing}
            >
              Add every value
            </Btn>
          )}
        </div>
      </div>
      <Hint>A value no case names leaves through Otherwise.</Hint>
    </>
  );
}
