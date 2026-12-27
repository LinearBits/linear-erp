import { useMemo, useState } from 'react';
import { PlusIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, Hint, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { DetailRow } from '@erp/components/DetailRow';
import { Segments } from '@erp/components/Segments';
import { conditionExpression, withUsedFields } from '../lib/conditionExpression';
import {
  comparisonsFor,
  compareWords,
  conditionWords,
  needsValue,
  NO_CONDITION,
  type Comparison,
  type ConditionLine,
  type ConditionList,
} from '../lib/conditions';
import { readCondition } from '../lib/conditionText';
import { answerText, fieldText, findField, type FieldChoice } from '../lib/recordFields';
import { pathText, readOptionalValue, stepReference } from '../lib/stepValues';
import type { WorkflowNodeData } from '../lib/types';
import { record } from '../lib/value';
import { recordTitle, referenceWords } from '../lib/valueChoices';
import { ChoicePicker } from '../components/ChoicePicker';
import { SELECT_CLS, type Patch } from './fieldKit';
import { RecordFieldsNotice } from './RecordFieldsNotice';
import { RemoveLine } from './RemoveLine';
import { useStepScope } from './stepScope';
import { CodeWithFields } from './TextWithFields';
import { ValueField } from './ValueField';

const MATCHES = [
  { value: 'all', label: 'All of these' },
  { value: 'any', label: 'Any of these' },
] as const;

const EMPTY_LINE: ConditionLine = { field: '', compare: 'equals' };

/** A line about another field: what still fits the new field stays. */
function withField(line: ConditionLine, field: string, choice: FieldChoice | undefined) {
  const kind = choice?.kind;
  const allowed = comparisonsFor(choice);
  const sameKind = kind === line.kind && !choice?.options && kind !== 'record';
  return {
    field,
    compare: allowed.includes(line.compare) ? line.compare : allowed[0]!,
    ...(kind ? { kind } : {}),
    ...(sameKind && line.value ? { value: line.value } : {}),
  };
}

function LineFields({
  line,
  position,
  fields,
  isNew,
  onChange,
  onRemove,
}: {
  readonly line: ConditionLine;
  readonly position: number;
  readonly fields: readonly FieldChoice[];
  /** Just added: asks for its field at once. */
  readonly isNew: boolean;
  readonly onChange: (line: ConditionLine) => void;
  readonly onRemove: () => void;
}) {
  const choice = findField(fields, line.field);
  const kind = choice?.kind ?? line.kind;
  const offered = comparisonsFor(choice);
  const comparisons = offered.includes(line.compare) ? offered : [line.compare, ...offered];
  const name = `condition ${position}`;
  return (
    <li
      data-row-key={position}
      className={cn(RADIUS_CTRL, 'flex flex-col gap-1.5 border border-edge bg-panel2 p-2')}
    >
      <div className="flex items-start gap-1">
        <div className="min-w-0 flex-1">
          <ChoicePicker
            label={`Field of ${name}`}
            placeholder="Choose a field"
            openAtOnce={isNew}
            value={line.field}
            unknownLabel={fieldText(line.field)}
            choices={fields.map(({ name: value, label }) => ({ value, label }))}
            onChange={(field) => onChange(withField(line, field, findField(fields, field)))}
            onType={(field) => onChange(withField(line, field, undefined))}
            typeLabel={(text) => `Use the stored name “${text}”`}
          />
        </div>
        <RemoveLine label={`Remove ${name}`} className="mt-1" onRemove={onRemove} />
      </div>
      {line.field && (
        <>
          {comparisons.length > 1 && (
            <select
              aria-label={`Comparison of ${name}`}
              className={SELECT_CLS}
              value={line.compare}
              onChange={(event) => onChange({ ...line, compare: event.target.value as Comparison })}
            >
              {comparisons.map((compare) => (
                <option key={compare} value={compare}>
                  {compareWords(compare, kind)}
                </option>
              ))}
            </select>
          )}
          {needsValue(line.compare) && (
            <ValueField
              key={line.field}
              inLine
              name={`condition-${position}`}
              target={{
                label: `Value of ${name}`,
                kind,
                options: choice?.options,
                record: choice?.record,
              }}
              value={line.value}
              onChange={(value) => onChange({ ...line, value })}
            />
          )}
        </>
      )}
    </li>
  );
}

function ConditionBuilder({
  list,
  onChange,
}: {
  readonly list: ConditionList;
  readonly onChange: (list: ConditionList) => void;
}) {
  const scope = useStepScope();
  const [added, setAdded] = useState<number | null>(null);
  // Without a record of its own, a new condition looks at what the last step answered.
  const source =
    list.source ||
    (scope.fields.length === 0 && list.lines.length === 0 ? (scope.results.at(-1)?.id ?? '') : '');
  const step = scope.results.find(({ id }) => id === source);
  const fields = source ? (step?.fields ?? []) : scope.fields;
  const labelOf = (name: string) =>
    findField(fields, name)?.label ?? (source ? answerText(name) : fieldText(name));
  /** Every line says what its field holds once that is known, which decides how it is stored. */
  const setLines = (lines: readonly ConditionLine[]) =>
    onChange({
      ...list,
      source,
      lines: lines.map((line) => {
        const kind = findField(fields, line.field)?.kind;
        return kind && kind !== line.kind ? { ...line, kind } : line;
      }),
    });
  const lines = list.lines.length > 0 ? list.lines : [EMPTY_LINE];
  const finished = list.lines.filter((line) => line.field);
  return (
    <>
      {(scope.results.length > 0 || source) && (
        <Field label="Look at">
          <select
            className={SELECT_CLS}
            value={source}
            onChange={(event) => onChange({ ...list, source: event.target.value, lines: [] })}
          >
            {(scope.fields.length > 0 || !source) && (
              <option value="">
                {scope.recordType
                  ? recordTitle(scope.recordType)
                  : 'The record that started the run'}
              </option>
            )}
            {source && !step && <option value={source}>A step that is not before this one</option>}
            {scope.results.map((result) => (
              <option key={result.id} value={result.id}>
                What “{result.title}” answered
              </option>
            ))}
          </select>
        </Field>
      )}
      {!source && <RecordFieldsNotice />}
      {lines.length > 1 && (
        <Segments
          label="How many of the conditions must hold"
          options={MATCHES}
          value={list.match}
          onChange={(match) => onChange({ ...list, match })}
        />
      )}
      <ul className="flex flex-col gap-2" aria-label="Conditions">
        {lines.map((line, index) => (
          <LineFields
            key={index}
            line={line}
            position={index + 1}
            fields={fields}
            isNew={index === added}
            onChange={(next) => setLines(lines.map((old, at) => (at === index ? next : old)))}
            onRemove={() => setLines(lines.filter((_, at) => at !== index))}
          />
        ))}
      </ul>
      <Btn
        variant="ghost"
        icon={<PlusIcon aria-hidden="true" className="size-3.5" />}
        onClick={() => {
          setAdded(lines.length);
          setLines([...lines, EMPTY_LINE]);
        }}
      >
        Add a condition
      </Btn>
      {finished.length > 0 && (
        <p className={cn(chromeText.sm, 'text-ink2 wrap-anywhere')}>
          Takes the Yes exit when {conditionWords({ ...list, source, lines: finished }, labelOf)}.
        </p>
      )}
    </>
  );
}

/** What each name of the text stands for, when the condition reads more than one record or step. */
function NamesInText({ names }: { readonly names: readonly (readonly [string, unknown])[] }) {
  const scope = useStepScope();
  return (
    <dl aria-label="What the names stand for" className="m-0">
      {names.map(([name, raw]) => {
        const value = readOptionalValue(raw);
        return (
          <DetailRow key={name} property={<code>{name}</code>}>
            {(value && referenceWords(value, scope)) || String(raw)}
          </DetailRow>
        );
      })}
    </dl>
  );
}

function ConditionText({
  data,
  onChange,
}: {
  readonly data: WorkflowNodeData;
  readonly onChange: Patch;
}) {
  const scope = useStepScope();
  const expression = data.expression ?? '';
  const names = record(data.expressionInput);
  const named = Object.entries(names);
  const list = readCondition({ cel_expression: expression, input: data.expressionInput });
  const step =
    typeof data.expressionInput === 'string' ? stepReference(data.expressionInput)?.step : '';
  const choices = useMemo(
    () =>
      ((step ? scope.results.find(({ id }) => id === step)?.fields : scope.fields) ?? []).map(
        ({ name, label }) => ({ value: pathText(name), label, note: name }),
      ),
    [scope, step],
  );
  return (
    <>
      <CodeWithFields
        label="Condition as text"
        hint={`Fields by their stored names${step ? ', read from the answer of an earlier step' : ''}, such as total > 1000 && status == "confirmed".`}
        value={expression}
        choices={choices}
        onChange={(next) =>
          onChange({
            expression: next,
            ...(named.length > 0
              ? { expressionInput: withUsedFields(names, next, scope.fields) }
              : {}),
          })
        }
      />
      {named.length > 0 && <NamesInText names={named} />}
      {list ? (
        <Btn
          variant="ghost"
          onClick={() =>
            onChange({ conditions: list, expression: undefined, expressionInput: undefined })
          }
        >
          Show as a list
        </Btn>
      ) : (
        <Hint>This condition says more than the list can show, so it stays text.</Hint>
      )}
    </>
  );
}

/** What a condition asks: a list of comparisons on chosen fields, or text for what a list cannot say. */
export function ConditionFields({
  data,
  onChange,
}: {
  readonly data: WorkflowNodeData;
  readonly onChange: Patch;
}) {
  if (!data.conditions && data.expression !== undefined)
    return <ConditionText data={data} onChange={onChange} />;
  const list = data.conditions ?? NO_CONDITION;
  return (
    <>
      <ConditionBuilder list={list} onChange={(conditions) => onChange({ conditions })} />
      <Btn
        variant="quiet"
        size="xs"
        className="self-start"
        onClick={() => {
          const { cel_expression: expression, input } = conditionExpression(list);
          onChange({ conditions: undefined, expression, expressionInput: input });
        }}
      >
        Write it as text
      </Btn>
    </>
  );
}
