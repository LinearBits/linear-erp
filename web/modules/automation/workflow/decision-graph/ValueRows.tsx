import { useId, useState } from 'react';
import { PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, TextInput } from '@linearbits/sdk/ui';
import { ErpSwitch } from '@erp/components/PageKit';
import { AnswerCell } from '../decision-table/AnswerCell';
import { cellSelect } from '../decision-table/CellInputs';
import { answerCellProblem } from '../decision-table/problems';
import {
  answerLabel,
  unlistedField,
  type RuleOption,
  type RuleVocabulary,
} from '../lib/ruleFields';
import { freshId, type ExpressionNode, type ExpressionRow } from './graph';

const OWN = 'own:';

/** One value a step sets: an answer of the rule, or a name of its own for the steps after it. */
function ValueRow({
  row,
  index,
  only,
  taken,
  words,
  roles,
  onChange,
  onRemove,
}: {
  readonly row: ExpressionRow;
  readonly index: number;
  readonly only: boolean;
  readonly taken: readonly string[];
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly onChange: (row: ExpressionRow) => void;
  readonly onRemove: () => void;
}) {
  const problemId = useId();
  const key = row.key.trim();
  const listed = words.answerByPath.get(key);
  const [own, setOwn] = useState(key !== '' && !listed);
  const field = listed ?? unlistedField(key);
  const problem = row.value.trim() === '' ? null : answerCellProblem(field, row.value);
  const name = `Value ${index + 1}`;
  return (
    <li data-row-key={row.id} className="flex min-w-0 flex-wrap items-start gap-1.5">
      <div className="flex min-w-0 flex-[1_1_9rem] flex-col gap-1">
        <select
          aria-label={`${name}: what it sets`}
          className={cellSelect(undefined)}
          value={own ? OWN : key}
          onChange={(event) => {
            const next = event.target.value;
            setOwn(next === OWN);
            onChange({ ...row, key: next === OWN ? '' : next, value: '' });
          }}
        >
          {key === '' && !own && <option value="">Choose…</option>}
          {words.answers.map((answer) => (
            <option
              key={answer.path}
              value={answer.path}
              disabled={answer.path !== key && taken.includes(answer.path)}
            >
              {answerLabel(words, answer.path)}
            </option>
          ))}
          <option value={OWN}>A name of its own</option>
        </select>
        {own && (
          <TextInput
            aria-label={`${name}: its name`}
            value={row.key}
            spellCheck={false}
            placeholder="discount_total"
            className="font-mono text-xs"
            onChange={(event) => onChange({ ...row, key: event.target.value })}
          />
        )}
      </div>
      <div className="min-w-0 flex-[2_1_12rem]">
        <AnswerCell
          key={own ? OWN : key}
          name={name}
          marks={problem ? { 'aria-invalid': true, 'aria-describedby': problemId } : {}}
          field={field}
          words={words}
          roles={roles}
          value={row.value}
          onChange={(value) => onChange({ ...row, value })}
        />
        {problem && (
          <p id={problemId} className={cn(chromeText.xs, 'm-0 mt-1 text-bad')}>
            {problem}
          </p>
        )}
      </div>
      <Btn
        size="sm"
        variant="quiet"
        aria-label={`Remove value ${index + 1}`}
        disabled={only}
        icon={<Trash2Icon aria-hidden="true" className="size-3" />}
        onClick={onRemove}
      />
    </li>
  );
}

/** The values a step sets, for the answer or for the steps after it. */
export function ValueRows({
  step,
  words,
  roles,
  onChange,
}: {
  readonly step: ExpressionNode;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly onChange: (step: ExpressionNode) => void;
}) {
  return (
    <>
      <ul
        className="m-0 flex list-none flex-col gap-2 p-0"
        aria-label={`Values set by ${step.name}`}
      >
        {step.rows.map((row, index) => (
          <ValueRow
            key={row.id}
            row={row}
            index={index}
            only={step.rows.length === 1}
            taken={step.rows.map((other) => other.key.trim())}
            words={words}
            roles={roles}
            onChange={(next) =>
              onChange({ ...step, rows: step.rows.map((r) => (r.id === row.id ? next : r)) })
            }
            onRemove={() => onChange({ ...step, rows: step.rows.filter((r) => r.id !== row.id) })}
          />
        ))}
      </ul>
      <Btn
        size="xs"
        className="self-start"
        icon={<PlusIcon aria-hidden="true" className="size-3" />}
        onClick={() =>
          onChange({ ...step, rows: [...step.rows, { id: freshId('expr'), key: '', value: '' }] })
        }
      >
        Add a value
      </Btn>
      <ErpSwitch
        label="Pass on what came in"
        hint="On: the next step can also read everything this step was given. Off: only the values set here go on."
        checked={step.passThrough}
        onChange={(passThrough) => onChange({ ...step, passThrough })}
      />
    </>
  );
}
