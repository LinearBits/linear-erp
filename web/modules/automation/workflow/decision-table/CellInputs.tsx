import { useId, type ReactNode } from 'react';
import { PlusIcon, XIcon } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS, RADIUS_CTRL, TextInput } from '@linearbits/sdk/ui';
import { RefPicker } from '@erp/components/RefPicker';
import type { RuleField, RuleFieldGroup, RuleOption } from '../lib/ruleFields';
import { cellText, unquoted } from './cells';
import { dayParts, dayValue, type DayMode, type DayParts } from './cellEdit';

/** The controls a cell of a decision table is typed or chosen with. */

/** Marks a control as holding what the element `aria-describedby` says is wrong. */
export interface CellMarks {
  readonly 'aria-invalid'?: true;
  readonly 'aria-describedby'?: string;
}

export const YES_NO: readonly RuleOption[] = [
  { value: 'true', label: 'Yes' },
  { value: 'false', label: 'No' },
];

export const cellInput = (marks: CellMarks | undefined, className?: string) =>
  cn(INPUT_CLS, 'text-xs', marks?.['aria-invalid'] && 'border-bad', className);
export const cellSelect = (marks: CellMarks | undefined, className?: string) =>
  cn(cellInput(marks, className), 'erp-select');

interface ControlProps {
  /** The control's accessible name. */
  readonly name: string;
  readonly marks?: CellMarks | undefined;
}

/** One value out of a list. A stored one the list does not have stays, by its own name. */
export function ChoiceSelect({
  name,
  marks,
  value,
  options,
  onChange,
}: ControlProps & {
  readonly value: string;
  readonly options: readonly RuleOption[];
  readonly onChange: (value: string) => void;
}) {
  const listed = options.some((option) => option.value === value);
  return (
    <select
      {...marks}
      aria-label={name}
      className={cellSelect(marks)}
      value={value}
      onChange={(event) => onChange(event.target.value)}
    >
      {value === '' && <option value="">Choose…</option>}
      {value !== '' && !listed && <option value={value}>{value}</option>}
      {options.map((option) => (
        <option key={option.value} value={option.value}>
          {option.label}
        </option>
      ))}
    </select>
  );
}

/** Several values out of a list: each one chosen can be taken out again, and one more added. */
export function ManyChoices({
  name,
  marks,
  values,
  options,
  add = 'Add…',
  onChange,
}: ControlProps & {
  readonly values: readonly string[];
  readonly options: readonly RuleOption[];
  readonly add?: string | undefined;
  readonly onChange: (values: readonly string[]) => void;
}) {
  const label = (value: string) => options.find((o) => o.value === value)?.label ?? value;
  const left = options.filter((option) => !values.includes(option.value));
  return (
    <div role="group" aria-label={name} className="flex min-w-0 flex-wrap items-center gap-1">
      {values.map((value) => (
        <button
          key={value}
          type="button"
          tabIndex={0}
          aria-label={`${name}: take out ${label(value)}`}
          onClick={() => onChange(values.filter((other) => other !== value))}
          className={cn(
            chromeText.xs,
            focusRing,
            RADIUS_CTRL,
            'inline-flex min-h-6 max-w-full items-center gap-1 border border-edge bg-panel2 px-1.5 text-ink hover:border-edge2',
          )}
        >
          <span className="truncate">{label(value)}</span>
          <XIcon aria-hidden="true" className="size-3 shrink-0 text-ink3" />
        </button>
      ))}
      {left.length > 0 && (
        <span className="relative inline-flex min-w-24 flex-1">
          <PlusIcon
            aria-hidden="true"
            className="pointer-events-none absolute start-1.5 top-1/2 size-3 -translate-y-1/2 text-ink3"
          />
          <select
            {...marks}
            aria-label={`${name}: add`}
            className={cellSelect(marks, 'ps-5')}
            value=""
            onChange={(event) => onChange([...values, event.target.value])}
          >
            <option value="">{add}</option>
            {left.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </span>
      )}
    </div>
  );
}

/** Another field of the rule, chosen by its label within its group. */
export function FieldSelect({
  name,
  marks,
  groups,
  value,
  onChange,
}: ControlProps & {
  readonly groups: readonly RuleFieldGroup[];
  readonly value: string;
  readonly onChange: (path: string) => void;
}) {
  const listed = groups.some((group) => group.fields.some((field) => field.path === value));
  return (
    <select
      {...marks}
      aria-label={name}
      className={cellSelect(marks)}
      value={value}
      onChange={(event) => onChange(event.target.value)}
    >
      {value === '' && <option value="">Choose a field…</option>}
      {value !== '' && !listed && <option value={value}>{value}</option>}
      {groups.map((group) => (
        <optgroup key={`${group.name}|${group.label}`} label={group.label}>
          {group.fields.map((field) => (
            <option key={field.path} value={field.path}>
              {field.label}
            </option>
          ))}
        </optgroup>
      ))}
    </select>
  );
}

const DAY_MODES: readonly { readonly value: DayMode; readonly label: string }[] = [
  { value: 'date', label: 'A date' },
  { value: 'today', label: 'Today' },
  { value: 'ago', label: 'Days ago' },
  { value: 'ahead', label: 'Days from today' },
];

/** The date, or the number of days, of a day whose kind is chosen already. */
export function DayValueInput({
  name,
  marks,
  parts,
  onChange,
}: ControlProps & {
  readonly parts: DayParts;
  readonly onChange: (parts: DayParts) => void;
}) {
  if (parts.mode === 'today') return null;
  if (parts.mode === 'date') {
    return (
      <input
        {...marks}
        type="date"
        aria-label={name}
        className={cellInput(marks)}
        value={parts.date}
        onChange={(event) => onChange({ ...parts, date: event.target.value })}
      />
    );
  }
  return (
    <TextInput
      {...marks}
      inputMode="numeric"
      aria-label={`${name}: number of days`}
      placeholder="30"
      className={cellInput(marks)}
      value={parts.days}
      onChange={(event) => onChange({ ...parts, days: event.target.value })}
    />
  );
}

/** A day a date is compared with: a date, today, or days before or after it. */
export function DayInput({
  name,
  marks,
  value,
  onChange,
}: ControlProps & {
  readonly value: string;
  readonly onChange: (value: string) => void;
}) {
  const parts = dayParts(value);
  return (
    <div className="flex min-w-0 flex-wrap gap-1 [&>*]:min-w-0 [&>*]:flex-[1_1_6rem]">
      <select
        aria-label={`${name}: which day`}
        className={cellSelect(undefined)}
        value={parts.mode}
        onChange={(event) =>
          onChange(dayValue({ mode: event.target.value as DayMode, date: '', days: '' }))
        }
      >
        {DAY_MODES.map((mode) => (
          <option key={mode.value} value={mode.value}>
            {mode.label}
          </option>
        ))}
      </select>
      <DayValueInput
        name={name}
        marks={marks}
        parts={parts}
        onChange={(next) => onChange(dayValue(next))}
      />
    </div>
  );
}

/** One value of a field, by what it holds. Text gets its quotation marks on the way. */
export function ValueInput({
  name,
  marks,
  field,
  roles,
  value,
  onChange,
}: ControlProps & {
  readonly field: RuleField;
  readonly roles: readonly RuleOption[];
  readonly value: string;
  readonly onChange: (value: string) => void;
}): ReactNode {
  const suggestions = useId();
  const plain = unquoted(value);
  const typed = (text: string) => onChange(text === '' ? '' : cellText(text));

  if (field.kind === 'record' && field.record) {
    return (
      <RefPicker
        {...marks}
        entity={field.record}
        allowCreate={false}
        name={name}
        label={name}
        value={plain}
        onChange={typed}
      />
    );
  }
  if (field.options || field.kind === 'role') {
    return (
      <ChoiceSelect
        name={name}
        marks={marks}
        value={plain}
        options={field.options ?? roles}
        onChange={typed}
      />
    );
  }
  if (field.kind === 'yes_no') {
    return (
      <ChoiceSelect name={name} marks={marks} value={value} options={YES_NO} onChange={onChange} />
    );
  }
  const asText = field.kind === 'text';
  return (
    <>
      <TextInput
        {...marks}
        aria-label={name}
        className={cellInput(marks)}
        inputMode={field.kind === 'number' ? 'decimal' : undefined}
        list={field.examples ? suggestions : undefined}
        placeholder={field.kind === 'number' ? '0' : asText ? 'Text' : 'Value'}
        value={asText ? plain : value}
        onChange={(event) => (asText ? typed : onChange)(event.target.value)}
      />
      {field.examples && (
        <datalist id={suggestions}>
          {field.examples.map((example) => (
            <option key={example} value={example} />
          ))}
        </datalist>
      )}
    </>
  );
}
