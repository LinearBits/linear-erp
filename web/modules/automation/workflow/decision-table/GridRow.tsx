import {
  ArrowDownIcon,
  ArrowUpIcon,
  CircleCheckIcon,
  CopyIcon,
  PlusIcon,
  Trash2Icon,
  TriangleAlertIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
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

/** One row: selection checkbox, index + health chip, conditions, answers, note, and row actions. */
export function GridRow({
  id,
  doc,
  row,
  index,
  words,
  roles,
  decided,
  compact = false,
  selected = false,
  duplicate = false,
  shadowed = false,
  problems,
  onSelect,
  onCondition,
  onAnswer,
  onNote,
  onMove,
  onInsertBelow,
  onCopy,
  onRemove,
}: {
  readonly id: string;
  readonly doc: DecisionTableDoc;
  readonly row: DecisionRuleRow;
  readonly index: number;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly decided: boolean;
  readonly compact?: boolean | undefined;
  readonly selected?: boolean | undefined;
  readonly duplicate?: boolean | undefined;
  readonly shadowed?: boolean | undefined;
  readonly problems: readonly TableProblem[];
  readonly onSelect?: ((checked: boolean) => void) | undefined;
  readonly onCondition: (field: string, cell: DecisionCellCondition) => void;
  readonly onAnswer: (field: string, value: string) => void;
  readonly onNote: (note: string) => void;
  readonly onMove: (delta: -1 | 1) => void;
  readonly onInsertBelow?: (() => void) | undefined;
  readonly onCopy: () => void;
  readonly onRemove: () => void;
}) {
  const number = index + 1;
  const whole = problems.filter((problem) => !problem.field);
  const at = (side: ColumnSide, field: string) =>
    problems.filter((problem) => problem.side === side && problem.field === field);
  const padY = compact ? 'py-1' : 'py-1.5';
  const cellProps = (side: ColumnSide, field: string) => ({
    'data-rule-cell': cellKey(number, side, field),
    className: cn(
      'px-1.5 align-top max-md:block max-md:border-0 max-md:p-0',
      padY,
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
        onKeyDown={(event) => {
          if (!event.altKey) return;
          if (event.key === 'ArrowUp' && index > 0) {
            event.preventDefault();
            onMove(-1);
          } else if (event.key === 'ArrowDown' && index < doc.rules.length - 1) {
            event.preventDefault();
            onMove(1);
          }
        }}
        className={cn(
          'group max-md:grid max-md:gap-2.5 max-md:p-2.5',
          decided && 'bg-goodbg/50',
          selected && !decided && 'bg-accentbg/35',
          shadowed && !decided && 'opacity-70',
          whole.length > 0 && 'border-b-0',
        )}
      >
        <th
          scope="row"
          className={cn(
            'erp-num sticky start-0 z-[1] bg-inherit px-2 text-end align-top text-xs font-normal text-ink3 max-md:static max-md:p-0 max-md:text-start',
            compact ? 'py-1.5' : 'py-2.5',
          )}
        >
          <span className="inline-flex items-center gap-1.5">
            {onSelect && (
              <input
                type="checkbox"
                aria-label={`Select row ${number}`}
                checked={selected}
                onChange={(event) => onSelect(event.target.checked)}
                className="size-3.5 rounded border-edge accent-accent"
              />
            )}
            <span className="md:hidden">Row </span>
            {number}
            {decided && (
              <span className="inline-flex text-good" title="This row decided in the last try">
                <CircleCheckIcon aria-hidden="true" className="size-3" />
                <span className="sr-only">Decided in the last try</span>
              </span>
            )}
            {shadowed && (
              <Chip tone="bad" icon={null} className="px-1 py-0">
                Unreachable
              </Chip>
            )}
            {duplicate && !shadowed && (
              <Chip tone="warn" icon={null} className="px-1 py-0">
                Dup
              </Chip>
            )}
          </span>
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
        <td
          className={cn(
            'min-w-[8.5rem] border-s border-edge px-1.5 align-top max-md:border-0 max-md:p-0',
            padY,
          )}
        >
          <input
            type="text"
            aria-label={`Row ${number} note`}
            className={cn(INPUT_CLS, 'text-xs', compact && 'h-7 py-0.5')}
            value={row.description ?? ''}
            placeholder="Note"
            onChange={(event) => onNote(event.target.value)}
          />
        </td>
        <td
          className={cn(
            'px-1.5 text-end align-top whitespace-nowrap max-md:p-0 max-md:text-start',
            padY,
          )}
        >
          <Btn
            size="xs"
            variant="quiet"
            aria-label={`Move row ${number} up`}
            title="Move up (Alt+↑)"
            data-move={-1}
            disabled={index === 0}
            icon={<ArrowUpIcon aria-hidden="true" className="size-3" />}
            onClick={() => onMove(-1)}
          />
          <Btn
            size="xs"
            variant="quiet"
            aria-label={`Move row ${number} down`}
            title="Move down (Alt+↓)"
            data-move={1}
            disabled={index === doc.rules.length - 1}
            icon={<ArrowDownIcon aria-hidden="true" className="size-3" />}
            onClick={() => onMove(1)}
          />
          {onInsertBelow && (
            <Btn
              size="xs"
              variant="quiet"
              aria-label={`Insert row below row ${number}`}
              title="Insert below"
              icon={<PlusIcon aria-hidden="true" className="size-3" />}
              onClick={onInsertBelow}
            />
          )}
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
