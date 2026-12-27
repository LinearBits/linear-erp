import {
  ArrowDownIcon,
  ArrowUpIcon,
  CircleCheckIcon,
  CopyIcon,
  Trash2Icon,
  TriangleAlertIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import type { RuleOption, RuleVocabulary } from '../lib/ruleFields';
import { AnswerCell } from './AnswerCell';
import type { CellMarks } from './CellInputs';
import { ConditionCell } from './ConditionCell';
import { ANY_VALUE, type DecisionCellCondition } from './conditions';
import { columnField, columnLabel } from './GridColumns';
import { cellKey, rowMark } from './gridCells';
import type { ColumnSide } from './gridEdit';
import type { DecisionRuleRow, DecisionTableDoc } from './model';
import { answerCellProblem, conditionCellProblem, type TableProblem } from './problems';

/** What is said about one cell: what keeps it from being saved, then what the server found. */
function Said({
  id,
  problem,
  found,
}: {
  readonly id: string;
  readonly problem: string | null;
  readonly found: readonly TableProblem[];
}) {
  if (!problem && found.length === 0) return null;
  return (
    <span id={id} className={cn(chromeText.xs, 'mt-1 block max-w-[20rem]')}>
      {problem && <span className="block text-bad">{problem}</span>}
      {!problem &&
        found.map((issue) => (
          <span
            key={issue.message}
            className={cn('block', issue.severity === 'error' ? 'text-bad' : 'text-warn')}
          >
            {issue.message}
          </span>
        ))}
    </span>
  );
}

const marksFor = (id: string, problem: string | null, found: readonly TableProblem[]): CellMarks =>
  problem || found.length > 0
    ? {
        ...(problem || found.some((issue) => issue.severity === 'error')
          ? { 'aria-invalid': true as const }
          : {}),
        'aria-describedby': id,
      }
    : {};

/** One row: what must be so, what then happens, a note, and what moves the row. */
export function GridRow({
  id,
  doc,
  row,
  index,
  words,
  roles,
  decided,
  problems,
  onCondition,
  onAnswer,
  onNote,
  onMove,
  onCopy,
  onRemove,
}: {
  /** Starts the ids of what is said about the row's cells. */
  readonly id: string;
  readonly doc: DecisionTableDoc;
  readonly row: DecisionRuleRow;
  readonly index: number;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  /** The row decided in the last try. */
  readonly decided: boolean;
  /** What the server found in the row. */
  readonly problems: readonly TableProblem[];
  readonly onCondition: (field: string, cell: DecisionCellCondition) => void;
  readonly onAnswer: (field: string, value: string) => void;
  readonly onNote: (note: string) => void;
  readonly onMove: (delta: -1 | 1) => void;
  readonly onCopy: () => void;
  readonly onRemove: () => void;
}) {
  const number = index + 1;
  const whole = problems.filter((problem) => !problem.field);
  const at = (side: ColumnSide, field: string) =>
    problems.filter((problem) => problem.side === side && problem.field === field);
  const cellProps = (side: ColumnSide, field: string) => ({
    'data-rule-cell': cellKey(number, side, field),
    className: cn(
      'px-1.5 py-1.5 align-top max-md:block max-md:border-0 max-md:p-0',
      side === 'output' && field === doc.outputs[0] && 'border-s border-edge',
    ),
  });
  const label = (side: ColumnSide, field: string) => (
    <span aria-hidden="true" className={cn(chromeText.xs, 'mb-0.5 block text-ink3 md:hidden')}>
      {columnLabel(side, field, words)}
    </span>
  );
  return (
    <>
      <tr
        {...rowMark(number)}
        data-row-key={row.id}
        className={cn(
          'max-md:grid max-md:gap-2.5 max-md:p-2.5',
          decided && 'bg-goodbg/50',
          whole.length > 0 && 'border-b-0',
        )}
      >
        <th
          scope="row"
          className="erp-num px-2 py-2.5 text-end align-top text-xs font-normal text-ink3 max-md:p-0 max-md:text-start"
        >
          <span className="md:hidden">Row </span>
          {number}
          {decided && (
            <span className="ms-1 inline-flex text-good" title="This row decided in the last try">
              <CircleCheckIcon aria-hidden="true" className="size-3" />
              <span className="sr-only">Decided in the last try</span>
            </span>
          )}
        </th>
        {doc.inputs.map((path, column) => {
          const field = columnField('input', path, words);
          const cell = row.when[path] ?? ANY_VALUE;
          const problem = conditionCellProblem(field, cell);
          const found = at('input', path);
          const said = `${id}-in-${column}`;
          return (
            <td key={path} {...cellProps('input', path)}>
              {label('input', path)}
              <ConditionCell
                name={`Row ${number} ${columnLabel('input', path, words)}`}
                marks={marksFor(said, problem, found)}
                field={field}
                words={words}
                roles={roles}
                cell={cell}
                onChange={(next) => onCondition(path, next)}
              />
              <Said id={said} problem={problem} found={found} />
            </td>
          );
        })}
        {doc.outputs.map((path, column) => {
          const field = columnField('output', path, words);
          const value = row.then[path] ?? '';
          const problem = answerCellProblem(field, value);
          const found = at('output', path);
          const said = `${id}-out-${column}`;
          return (
            <td key={path} {...cellProps('output', path)}>
              {label('output', path)}
              <AnswerCell
                name={`Row ${number} output ${columnLabel('output', path, words)}`}
                marks={marksFor(said, problem, found)}
                field={field}
                words={words}
                roles={roles}
                value={value}
                onChange={(next) => onAnswer(path, next)}
              />
              <Said id={said} problem={problem} found={found} />
            </td>
          );
        })}
        <td className="min-w-[10rem] border-s border-edge px-1.5 py-1.5 align-top max-md:border-0 max-md:p-0">
          <input
            type="text"
            aria-label={`Row ${number} note`}
            className={cn(INPUT_CLS, 'text-xs')}
            value={row.description ?? ''}
            placeholder="Note for yourself"
            onChange={(event) => onNote(event.target.value)}
          />
        </td>
        <td className="px-1.5 py-1.5 text-end align-top whitespace-nowrap max-md:p-0 max-md:text-start">
          <Btn
            size="xs"
            variant="quiet"
            aria-label={`Move row ${number} up`}
            title="Move up"
            data-move={-1}
            disabled={index === 0}
            icon={<ArrowUpIcon aria-hidden="true" className="size-3" />}
            onClick={() => onMove(-1)}
          />
          <Btn
            size="xs"
            variant="quiet"
            aria-label={`Move row ${number} down`}
            title="Move down"
            data-move={1}
            disabled={index === doc.rules.length - 1}
            icon={<ArrowDownIcon aria-hidden="true" className="size-3" />}
            onClick={() => onMove(1)}
          />
          <Btn
            size="xs"
            variant="quiet"
            aria-label={`Copy row ${number}`}
            title="Copy"
            icon={<CopyIcon aria-hidden="true" className="size-3" />}
            onClick={onCopy}
          />
          <Btn
            size="xs"
            variant="quiet"
            aria-label={`Delete row ${number}`}
            title="Delete"
            icon={<Trash2Icon aria-hidden="true" className="size-3" />}
            onClick={onRemove}
          />
        </td>
      </tr>
      {whole.length > 0 && (
        <tr className={cn('max-md:block', decided && 'bg-goodbg/50')}>
          <td className="max-md:hidden" />
          <td
            colSpan={doc.inputs.length + doc.outputs.length + 2}
            className={cn(chromeText.xs, 'px-2 pb-2 max-md:block')}
          >
            {whole.map((issue) => (
              <span
                key={issue.message}
                className={cn(
                  'flex items-start gap-1',
                  issue.severity === 'error' ? 'text-bad' : 'text-warn',
                )}
              >
                <TriangleAlertIcon aria-hidden="true" className="mt-0.5 size-3 shrink-0" />
                {issue.message}
              </span>
            ))}
          </td>
        </tr>
      )}
    </>
  );
}
