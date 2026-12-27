import { TextInput } from '@linearbits/sdk/ui';
import { formatList } from '@erp/kit/format';
import type { RuleField, RuleOption, RuleVocabulary } from '../lib/ruleFields';
import { changeOp, likeFields } from './cellEdit';
import {
  cellInput,
  cellSelect,
  DayInput,
  FieldSelect,
  ManyChoices,
  ValueInput,
  type CellMarks,
} from './CellInputs';
import {
  cellText,
  formulaOf,
  formulaText,
  isFormula,
  listItem,
  splitList,
  unquoted,
} from './cells';
import {
  FIELD_OPS,
  isDayOp,
  LIST_OPS,
  needsValue,
  rangeEnds,
  type ConditionOp,
  type DecisionCellCondition,
} from './conditions';
import { isNo, OP_WORDS, opsFor } from './words';

const WITH_FIELD = 'field:';

/** A condition as the choice in its first control: a comparison, one with a field, yes or no. */
function chosen(cell: DecisionCellCondition, field: RuleField): string {
  if (isFormula(cell.value) && cell.op !== 'expr') return `${WITH_FIELD}${cell.op}`;
  if (field.kind !== 'yes_no') return cell.op;
  if (isNo(cell)) return 'no';
  return cell.op === '==' && cell.value.trim() === 'true' ? 'yes' : cell.op;
}

function picked(choice: string, cell: DecisionCellCondition): DecisionCellCondition {
  if (choice === 'yes') return { op: '==', value: 'true' };
  if (choice === 'no') return { op: '!=', value: 'true' };
  const withField = choice.startsWith(WITH_FIELD);
  return changeOp(
    cell,
    (withField ? choice.slice(WITH_FIELD.length) : choice) as ConditionOp,
    withField,
  );
}

/** The two numbers of a range, each typed on its own. */
function RangeInput({
  name,
  marks,
  value,
  onChange,
}: {
  readonly name: string;
  readonly marks: CellMarks;
  readonly value: string;
  readonly onChange: (value: string) => void;
}) {
  const [from, to] = rangeEnds(value);
  const store = (a: string, b: string) => onChange(a === '' && b === '' ? '' : `${a}..${b}`);
  return (
    <div className="flex min-w-0 items-center gap-1 text-xs text-ink3">
      <TextInput
        {...marks}
        aria-label={`${name}: from`}
        inputMode="decimal"
        placeholder="0"
        className={cellInput(marks)}
        value={from}
        onChange={(event) => store(event.target.value.trim(), to)}
      />
      and
      <TextInput
        {...marks}
        aria-label={`${name}: to`}
        inputMode="decimal"
        placeholder="0"
        className={cellInput(marks)}
        value={to}
        onChange={(event) => store(from, event.target.value.trim())}
      />
    </div>
  );
}

function ConditionValue({
  name,
  marks,
  field,
  words,
  roles,
  cell,
  onChange,
}: {
  readonly name: string;
  readonly marks: CellMarks;
  readonly field: RuleField;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly cell: DecisionCellCondition;
  readonly onChange: (value: string) => void;
}) {
  if (cell.op === 'expr') {
    return (
      <TextInput
        {...marks}
        aria-label={name}
        spellCheck={false}
        className={cellInput(marks, 'font-mono')}
        placeholder="> customer.credit_limit * 0.8"
        value={cell.value}
        onChange={(event) => onChange(event.target.value)}
      />
    );
  }
  if (isFormula(cell.value)) {
    return (
      <FieldSelect
        name={name}
        marks={marks}
        groups={likeFields(words, field)}
        value={formulaOf(cell.value).trim()}
        onChange={(path) => onChange(formulaText(path))}
      />
    );
  }
  if (cell.op === 'between') {
    return <RangeInput name={name} marks={marks} value={cell.value} onChange={onChange} />;
  }
  if (isDayOp(cell.op)) {
    return <DayInput name={name} marks={marks} value={cell.value} onChange={onChange} />;
  }
  if (LIST_OPS.has(cell.op)) {
    const options =
      field.options ?? (field.kind === 'role' || field.kind === 'roles' ? roles : null);
    if (options) {
      return (
        <ManyChoices
          name={name}
          marks={marks}
          options={options}
          values={splitList(cell.value).map(unquoted)}
          onChange={(values) => onChange(values.map((v) => listItem(cellText(v))).join(', '))}
        />
      );
    }
    return (
      <TextInput
        {...marks}
        aria-label={name}
        className={cellInput(marks)}
        placeholder={formatList(field.examples?.slice(0, 2) ?? []) || 'One, another'}
        value={cell.value}
        onChange={(event) => onChange(event.target.value)}
      />
    );
  }
  const text = cell.op === 'contains' || cell.op === 'not_contains' || cell.op === 'starts';
  return (
    <ValueInput
      name={name}
      marks={marks}
      field={text ? { path: field.path, label: field.label, kind: 'any' } : field}
      roles={roles}
      value={cell.value}
      onChange={onChange}
    />
  );
}

/**
 * What a row asks of one field: a comparison in words that fits what the field
 * holds, and the control for its value. A comparison with another field and
 * the engine's own expression are the last choices.
 */
export function ConditionCell({
  name,
  marks,
  field,
  words,
  roles,
  cell,
  asks = false,
  onChange,
}: {
  /** What the cell is, for its controls' names: "Row 1 Total". */
  readonly name: string;
  readonly marks: CellMarks;
  readonly field: RuleField;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly cell: DecisionCellCondition;
  /** It has to ask something, in words: neither "can be anything" nor an expression is offered. */
  readonly asks?: boolean | undefined;
  readonly onChange: (cell: DecisionCellCondition) => void;
}) {
  const choice = chosen(cell, field);
  const yesNo = field.kind === 'yes_no';
  const ops = opsFor(field);
  const withField =
    likeFields(words, field).length > 0 ? ops.filter((op) => FIELD_OPS.has(op)) : [];
  const unusual =
    choice !== 'any' &&
    choice !== 'expr' &&
    choice !== 'yes' &&
    choice !== 'no' &&
    (choice.startsWith(WITH_FIELD)
      ? !withField.includes(cell.op)
      : yesNo || !ops.includes(cell.op));
  const settled = choice === 'yes' || choice === 'no' || !needsValue(cell.op);
  const nothing = asks ? 'Choose…' : OP_WORDS.any;
  return (
    <div className="flex min-w-0 flex-wrap items-start gap-1 [&>*]:min-w-0 [&>*]:flex-[1_1_8rem]">
      <select
        {...(settled ? marks : {})}
        aria-label={`${name} operator`}
        className={cellSelect(settled ? marks : undefined, cell.op === 'any' ? 'text-ink3' : '')}
        value={choice}
        onChange={(event) => onChange(picked(event.target.value, cell))}
      >
        {(!asks || cell.op === 'any') && <option value="any">{nothing}</option>}
        {yesNo ? (
          <>
            <option value="yes">is Yes</option>
            <option value="no">is No</option>
          </>
        ) : (
          ops.map((op) => (
            <option key={op} value={op}>
              {OP_WORDS[op]}
            </option>
          ))
        )}
        {unusual && (
          <option value={choice}>
            {OP_WORDS[cell.op]}
            {choice.startsWith(WITH_FIELD) ? ' the field' : ''}
          </option>
        )}
        {withField.length > 0 && (
          <optgroup label="Compared with another field">
            {withField.map((op) => (
              <option key={op} value={`${WITH_FIELD}${op}`}>
                {OP_WORDS[op]} the field
              </option>
            ))}
          </optgroup>
        )}
        {(!asks || cell.op === 'expr') && <option value="expr">Own expression</option>}
      </select>
      {!settled && (
        <ConditionValue
          name={`${name} value`}
          marks={marks}
          field={field}
          words={words}
          roles={roles}
          cell={cell}
          onChange={(value) => onChange({ op: cell.op, value })}
        />
      )}
    </div>
  );
}
