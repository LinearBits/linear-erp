import { useMemo, useState } from 'react';
import { cn, Field, Hint, Label, TextInput } from '@linearbits/sdk/ui';
import { RefPicker } from '@erp/components/RefPicker';
import { entityNoun } from '@erp/kit/entity';
import { hasTemplate } from '../lib/actions';
import { optionText, type FieldChoice } from '../lib/recordFields';
import {
  isValueSet,
  readStepValue,
  typedNumber,
  valueWords,
  writeStepValue,
  type StepValue,
} from '../lib/stepValues';
import { STARTER, valueChoices } from '../lib/valueChoices';
import { ChoicePicker } from '../components/ChoicePicker';
import { MONO_CLS, SELECT_CLS } from './fieldKit';
import { useStepScope } from './stepScope';
import { TextWithFields } from './TextWithFields';

export type ValueTarget = Pick<FieldChoice, 'label' | 'kind' | 'record' | 'options'>;

/** Where a value comes from, as the choice above its editor. */
type Source = 'fixed' | 'field' | 'today' | 'days' | 'starter' | 'nothing' | 'text';

function sourceOf(value: StepValue | undefined): Source {
  switch (value?.from) {
    case undefined:
    case 'fixed':
      return 'fixed';
    case 'field':
    case 'step':
      return 'field';
    case 'today':
      return value.days === 0 ? 'today' : 'days';
    case 'nothing':
      return 'nothing';
    case 'now':
      return 'text';
    case 'template':
      return value.text === STARTER ? 'starter' : 'text';
  }
}

const isDate = ({ kind }: ValueTarget) => kind === 'date' || kind === 'datetime';
const isText = ({ kind, options }: ValueTarget) =>
  !options?.length && (kind === 'text' || kind === undefined);

const certain = (entityType: string) =>
  entityType === 'User' ? 'A certain person' : `A certain ${entityNoun(entityType)}`;

function sourcesFor(
  target: ValueTarget,
  current: Source,
  { hasFields, clears }: { readonly hasFields: boolean; readonly clears: boolean },
): readonly (readonly [Source, string])[] {
  const all: readonly (readonly [Source, string, boolean])[] = [
    ['fixed', target.record ? certain(target.record) : 'A fixed value', target.kind !== 'data'],
    ['field', 'A field', hasFields],
    ['starter', 'The person who started it', target.record === 'User'],
    ['today', 'Today', isDate(target)],
    ['days', 'Days from today', isDate(target)],
    ['nothing', 'Nothing: empties the field', clears],
    // A text takes fields inside it already.
    ['text', 'Written as text', !isText(target)],
  ];
  return all.flatMap(([source, label, offered]) =>
    offered || source === current ? [[source, label] as const] : [],
  );
}

const FIRST_OF: Readonly<Record<Source, StepValue | undefined>> = {
  fixed: undefined,
  field: { from: 'field', field: '' },
  today: { from: 'today', days: 0 },
  days: { from: 'today', days: 7 },
  starter: { from: 'template', text: STARTER },
  nothing: { from: 'nothing' },
  text: { from: 'template', text: '' },
};

interface EditorProps {
  readonly target: ValueTarget;
  readonly value: StepValue | undefined;
  readonly onChange: (value: StepValue | undefined) => void;
  /** Names the field in the page: `condition-1`. */
  readonly name: string;
  readonly required?: boolean | undefined;
}

const fixedText = (value: StepValue | undefined): string =>
  value?.from === 'fixed' ? String(value.value) : '';

const YES_NO: readonly (readonly [string, string])[] = [
  ['true', 'Yes'],
  ['false', 'No'],
];

function OptionSelect({
  target,
  value,
  onChange,
  required,
  options,
}: EditorProps & { readonly options: readonly (readonly [string, string])[] }) {
  const current = fixedText(value);
  const known = options.some(([option]) => option === current);
  return (
    <Field label={target.label} dense required={required}>
      <select
        className={SELECT_CLS}
        value={current}
        onChange={({ target: { value: next } }) =>
          onChange(
            next === ''
              ? undefined
              : { from: 'fixed', value: target.kind === 'yes_no' ? next === 'true' : next },
          )
        }
      >
        <option value="">Choose</option>
        {current && !known && <option value={current}>{optionText(current)}</option>}
        {options.map(([option, label]) => (
          <option key={option} value={option}>
            {label}
          </option>
        ))}
      </select>
    </Field>
  );
}

/** A number, stored as one and shown as it is being typed ("12." on the way to "12.5"). */
function NumberInput({ target, value, onChange, required }: EditorProps) {
  const [draft, setDraft] = useState('');
  const stored = fixedText(value);
  const typed = typedNumber(draft);
  const shown = typed !== null && String(typed) === stored ? draft : stored;
  return (
    <Field
      label={target.label}
      dense
      required={required}
      error={stored && typedNumber(stored) === null ? 'Enter a number' : undefined}
    >
      <TextInput
        inputMode="decimal"
        value={shown}
        onChange={({ target: { value: text } }) => {
          setDraft(text);
          onChange(text === '' ? undefined : { from: 'fixed', value: typedNumber(text) ?? text });
        }}
      />
    </Field>
  );
}

/** What was typed for a field nobody described: a number when it reads as one. */
const guessed = (text: string): string | number => {
  const number = typedNumber(text);
  return number !== null && String(number) === text ? number : text;
};

function FixedValue(props: EditorProps) {
  const { target, value, onChange, name, required } = props;
  if (target.kind === 'yes_no') return <OptionSelect {...props} options={YES_NO} />;
  if (target.options?.length)
    return (
      <OptionSelect
        {...props}
        options={target.options.map((option) => [option, optionText(option)])}
      />
    );
  if (target.kind === 'number') return <NumberInput {...props} />;
  const text = fixedText(value);
  const setText = (next: string) =>
    onChange(next === '' ? undefined : { from: 'fixed', value: next });
  if (target.kind === 'record' && target.record)
    return (
      <Field label={target.label} dense required={required}>
        <RefPicker
          // The people of the company, for somebody who may not open the list of users too.
          entity={target.record === 'User' ? 'AssignableMember' : target.record}
          name={name}
          label={target.label}
          value={text}
          required={Boolean(required)}
          allowCreate={false}
          onChange={setText}
        />
      </Field>
    );
  if (isDate(target))
    return (
      <Field label={target.label} dense required={required}>
        <TextInput
          type="date"
          value={text.slice(0, 10)}
          onChange={(event) => setText(event.target.value)}
        />
      </Field>
    );
  return (
    <TextWithFields
      label={target.label}
      dense
      required={required}
      value={value?.from === 'template' ? value.text : text}
      onChange={(next) => {
        if (next === '') onChange(undefined);
        else if (hasTemplate(next)) onChange({ from: 'template', text: next });
        else onChange({ from: 'fixed', value: target.kind ? next : guessed(next) });
      }}
    />
  );
}

function DaysInput({
  days,
  onChange,
}: {
  /** Not a number while it is being retyped. */
  readonly days: number;
  readonly onChange: (value: StepValue) => void;
}) {
  return (
    <Field label="Days from today" hint="A minus counts back: -7 is a week ago." dense>
      <TextInput
        type="number"
        value={Number.isFinite(days) ? String(days) : ''}
        onChange={({ target: { value } }) =>
          onChange({ from: 'today', days: value === '' ? Number.NaN : Math.trunc(Number(value)) })
        }
      />
    </Field>
  );
}

/**
 * One value: typed, or read from the record, an earlier step, the calendar or
 * the person who started the run, with an editor that fits what it stands for.
 */
export function ValueField({
  clears = false,
  inLine = false,
  hint,
  className,
  ...props
}: EditorProps & {
  /** The value can also empty a field. */
  readonly clears?: boolean | undefined;
  /** It stands in a line that says what it is for: its label is only read out. */
  readonly inLine?: boolean | undefined;
  readonly hint?: string | undefined;
  readonly className?: string | undefined;
}) {
  const { target, value } = props;
  const scope = useStepScope();
  const choices = useMemo(
    () => valueChoices(scope, target.kind === undefined ? undefined : target),
    [scope, target],
  );
  // A value that says nothing yet does not say where it will come from: the last choice does.
  const [picked, setPicked] = useState<Source | null>(null);
  const isListed =
    value?.from === 'template' && choices.some((choice) => choice.value === value.text);
  const from =
    value?.from !== 'template' || value.text === STARTER
      ? sourceOf(value)
      : isText(target)
        ? 'fixed'
        : isListed
          ? 'field'
          : 'text';
  // A list or a document has no editor of its own.
  const read = from === 'fixed' && target.kind === 'data' ? 'text' : from;
  const source =
    !isValueSet(value) || (picked === 'days' && read === 'today') ? (picked ?? read) : read;
  const sources = sourcesFor(target, source, { hasFields: choices.length > 0, clears });
  const onChange = (next: StepValue | undefined) => {
    setPicked(source);
    props.onChange(next);
  };
  const chosen = sources.length > 1;
  return (
    <div
      className={cn(
        'flex min-w-0 flex-col gap-1.5',
        (inLine || chosen) && '[&_label_.shared-label]:sr-only',
        className,
      )}
    >
      {chosen && !inLine && (
        <span aria-hidden="true" className="-mb-0.5">
          <Label className="shared-field__label">
            {target.label}
            {props.required && <span className="ms-0.5 text-bad">*</span>}
          </Label>
        </span>
      )}
      {chosen && (
        <select
          aria-label={`Where “${target.label}” comes from`}
          className={cn(SELECT_CLS, 'text-ink2')}
          value={source}
          onChange={(event) => {
            const next = event.target.value as Source;
            setPicked(next);
            props.onChange(FIRST_OF[next]);
          }}
        >
          {sources.map(([option, label]) => (
            <option key={option} value={option}>
              {label}
            </option>
          ))}
        </select>
      )}
      {source === 'fixed' && <FixedValue {...props} onChange={onChange} />}
      {source === 'field' && (
        <Field label={target.label} dense required={props.required}>
          <ChoicePicker
            label={target.label}
            placeholder="Choose a field"
            value={isValueSet(value) ? String(writeStepValue(value)) : ''}
            unknownLabel={valueWords(value)}
            choices={choices}
            onChange={(next) => onChange(readStepValue(next) ?? undefined)}
          />
        </Field>
      )}
      {source === 'days' && (
        <DaysInput days={value?.from === 'today' ? value.days : Number.NaN} onChange={onChange} />
      )}
      {source === 'text' && (
        <Field label={target.label} dense required={props.required}>
          <TextInput
            className={MONO_CLS}
            placeholder="{{entity.total}}"
            value={value ? String(writeStepValue(value)) : ''}
            onChange={(event) => onChange({ from: 'template', text: event.target.value })}
          />
        </Field>
      )}
      {source === 'nothing' && <Hint>The step empties this field of the record.</Hint>}
      {hint && <Hint>{hint}</Hint>}
    </div>
  );
}
