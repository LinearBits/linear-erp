import { useState } from 'react';
import { TextInput } from '@linearbits/sdk/ui';
import {
  ANSWER_ALLOWED,
  type RuleField,
  type RuleOption,
  type RuleVocabulary,
} from '../lib/ruleFields';
import { splitRoles } from '../lib/ruleRoles';
import {
  answerDay,
  answerMode,
  changeAnswer,
  dayAnswer,
  likeFields,
  type AnswerMode,
} from './cellEdit';
import {
  cellInput,
  cellSelect,
  DayValueInput,
  FieldSelect,
  ManyChoices,
  ValueInput,
  type CellMarks,
} from './CellInputs';
import { cellText, formulaOf, formulaText, isFormula, unquoted } from './cells';

function valueLabel(field: RuleField): string {
  if (field.options) return 'This choice';
  switch (field.kind) {
    case 'text':
      return 'This text';
    case 'number':
      return 'This number';
    case 'record':
      return 'This record';
    case 'role':
      return 'This role';
    case 'roles':
      return 'One of these roles';
    default:
      return 'This value';
  }
}

const DAY_MODES: readonly { readonly value: AnswerMode; readonly label: string }[] = [
  { value: 'date', label: 'This date' },
  { value: 'today', label: 'Today' },
  { value: 'ahead', label: 'Days from today' },
  { value: 'ago', label: 'Days ago' },
];

interface AnswerCellProps {
  /** What the cell is, for its controls' names: "Row 1 output Fee". */
  readonly name: string;
  readonly marks: CellMarks;
  readonly field: RuleField;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly value: string;
  readonly onChange: (value: string) => void;
}

function FormulaInput({
  name,
  marks,
  value,
  onChange,
}: Pick<AnswerCellProps, 'name' | 'marks' | 'value' | 'onChange'>) {
  return (
    <TextInput
      {...marks}
      aria-label={name}
      spellCheck={false}
      className={cellInput(marks, 'font-mono')}
      placeholder="total * 0.1"
      value={formulaOf(value)}
      onChange={(event) => onChange(formulaText(event.target.value))}
    />
  );
}

/** Yes, no or nothing: the decision of a rule, and answers that are one or the other. */
function DecideCell({
  name,
  marks,
  field,
  words,
  value,
  mode,
  onMode,
  onChange,
}: AnswerCellProps & {
  readonly mode: AnswerMode;
  readonly onMode: (mode: AnswerMode) => void;
}) {
  const decision = words.hook && field.path === ANSWER_ALLOWED;
  const groups = likeFields(words, field);
  const plain = value.trim();
  const known = plain === '' || plain === 'true' || plain === 'false';
  return (
    <>
      <select
        {...(mode === 'value' ? marks : {})}
        aria-label={name}
        className={cellSelect(
          mode === 'value' ? marks : undefined,
          plain === '' ? 'text-ink3' : '',
        )}
        value={mode === 'value' ? plain : mode}
        onChange={(event) => {
          const next = event.target.value;
          if (next === 'field' || next === 'formula') onMode(next);
          else onChange(next);
        }}
      >
        <option value="">{decision ? 'Says nothing' : 'Nothing'}</option>
        <option value="true">{decision ? 'Allow it' : 'Yes'}</option>
        <option value="false">{decision ? 'Refuse it' : 'No'}</option>
        {mode === 'value' && !known && <option value={plain}>{unquoted(plain)}</option>}
        {(mode === 'field' || (!decision && groups.length > 0)) && (
          <option value="field">Same as another field</option>
        )}
        <option value="formula">Own formula</option>
      </select>
      {mode === 'field' && (
        <FieldSelect
          name={`${name}: field`}
          marks={marks}
          groups={groups}
          value={formulaOf(value).trim()}
          onChange={(path) => onChange(formulaText(path))}
        />
      )}
      {mode === 'formula' && (
        <FormulaInput name={`${name}: formula`} marks={marks} value={value} onChange={onChange} />
      )}
    </>
  );
}

function AnswerValue({
  name,
  marks,
  field,
  words,
  roles,
  value,
  mode,
  onChange,
}: AnswerCellProps & { readonly mode: AnswerMode }) {
  switch (mode) {
    case 'formula':
      return <FormulaInput name={name} marks={marks} value={value} onChange={onChange} />;
    case 'field':
      return (
        <FieldSelect
          name={name}
          marks={marks}
          groups={likeFields(words, field)}
          value={formulaOf(value).trim()}
          onChange={(path) => onChange(formulaText(path))}
        />
      );
    case 'value':
      return field.kind === 'roles' ? (
        <ManyChoices
          name={name}
          marks={marks}
          add="Add a role…"
          options={roles}
          values={splitRoles(unquoted(value.trim()))}
          onChange={(chosen) => onChange(chosen.length > 0 ? cellText(chosen.join(', ')) : '')}
        />
      ) : (
        <ValueInput
          name={name}
          marks={marks}
          field={field}
          roles={roles}
          value={value}
          onChange={onChange}
        />
      );
    default:
      return (
        <DayValueInput
          name={name}
          marks={marks}
          parts={answerDay(value) ?? { mode: 'date', date: '', days: '' }}
          onChange={(parts) => onChange(dayAnswer(parts))}
        />
      );
  }
}

/**
 * What a row answers in one field: a value that fits the field, the same as
 * another field, a day, or a formula of the engine. A blank value answers
 * nothing.
 */
export function AnswerCell(props: AnswerCellProps) {
  const { name, field, words, value, onChange } = props;
  // A formula can be the name of a field for a moment while it is typed.
  const [typing, setTyping] = useState(false);
  const mode = typing && isFormula(value) ? 'formula' : answerMode(value, field, words);
  const change = (next: AnswerMode) => {
    setTyping(next === 'formula');
    onChange(changeAnswer(value, next));
  };
  const layout = 'flex min-w-0 flex-wrap items-start gap-1 [&>*]:min-w-0 [&>*]:flex-[1_1_8rem]';

  if (field.kind === 'yes_no') {
    return (
      <div className={layout}>
        <DecideCell {...props} mode={mode} onMode={change} />
      </div>
    );
  }
  const days = field.kind === 'date' || field.kind === 'datetime';
  const same = mode === 'field' || likeFields(words, field).length > 0;
  return (
    <div className={layout}>
      <select
        aria-label={`${name}: how`}
        className={cellSelect(undefined, value.trim() === '' ? 'text-ink3' : '')}
        value={mode}
        onChange={(event) => change(event.target.value as AnswerMode)}
      >
        {days ? (
          DAY_MODES.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))
        ) : (
          <option value="value">{valueLabel(field)}</option>
        )}
        {same && <option value="field">Same as another field</option>}
        <option value="formula">Own formula</option>
      </select>
      <AnswerValue {...props} mode={mode} />
    </div>
  );
}
