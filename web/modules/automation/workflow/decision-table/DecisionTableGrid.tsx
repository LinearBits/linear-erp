import { useId, useState } from 'react';
import {
  AlertTriangleIcon,
  ArrowDownIcon,
  ArrowUpIcon,
  PlusIcon,
  Table2Icon,
  Trash2Icon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import type { LintIssue } from '../lib/logicStudio';
import { conditionProblem, outputProblem } from './jdm';
import {
  CONDITION_OPS,
  nextRuleId,
  type ConditionOp,
  type DecisionRuleRow,
  type DecisionTableDoc,
} from './model';

type ColumnSide = 'input' | 'output';

const columnName = (raw: string) => raw.trim().replace(/\s+/g, '_');

function withColumn(doc: DecisionTableDoc, side: ColumnSide, col: string): DecisionTableDoc {
  return side === 'input'
    ? {
        ...doc,
        inputs: [...doc.inputs, col],
        rules: doc.rules.map((r) => ({
          ...r,
          when: { ...r.when, [col]: { op: 'any', value: '' } },
        })),
      }
    : {
        ...doc,
        outputs: [...doc.outputs, col],
        rules: doc.rules.map((r) => ({ ...r, then: { ...r.then, [col]: '' } })),
      };
}

function withoutColumn(doc: DecisionTableDoc, side: ColumnSide, col: string): DecisionTableDoc {
  if (side === 'input') {
    return {
      ...doc,
      inputs: doc.inputs.filter((c) => c !== col),
      rules: doc.rules.map((r) => {
        const when = { ...r.when };
        delete when[col];
        return { ...r, when };
      }),
    };
  }
  return {
    ...doc,
    outputs: doc.outputs.filter((c) => c !== col),
    rules: doc.rules.map((r) => {
      const then = { ...r.then };
      delete then[col];
      return { ...r, then };
    }),
  };
}

function emptyRule(doc: DecisionTableDoc): DecisionRuleRow {
  const when: Record<string, { op: ConditionOp; value: string }> = {};
  for (const col of doc.inputs) when[col] = { op: 'any', value: '' };
  const then: Record<string, string> = {};
  for (const col of doc.outputs) then[col] = '';
  return { id: nextRuleId(), when, then };
}

/** A name box and button that add an input or output column; Enter adds too. */
function AddColumn({
  side,
  doc,
  onChange,
}: {
  readonly side: ColumnSide;
  readonly doc: DecisionTableDoc;
  readonly onChange: (next: DecisionTableDoc) => void;
}) {
  const [draft, setDraft] = useState('');
  const add = () => {
    const col = columnName(draft);
    const existing = side === 'input' ? doc.inputs : doc.outputs;
    if (!col || existing.includes(col)) return;
    onChange(withColumn(doc, side, col));
    setDraft('');
  };
  return (
    <div className="flex items-center gap-1.5">
      <TextInput
        value={draft}
        placeholder={side === 'input' ? 'New input field…' : 'New output field…'}
        aria-label={side === 'input' ? 'New input column' : 'New output column'}
        className="w-40"
        onChange={(e) => setDraft(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            add();
          }
        }}
      />
      <Btn
        size="xs"
        variant="ghost"
        icon={<PlusIcon aria-hidden="true" className="size-3" />}
        onClick={add}
      >
        {side === 'input' ? 'Input' : 'Output'}
      </Btn>
    </div>
  );
}

function ColumnHeader({
  side,
  col,
  removable,
  onRemove,
}: {
  readonly side: ColumnSide;
  readonly col: string;
  readonly removable: boolean;
  readonly onRemove: () => void;
}) {
  return (
    <th
      scope="col"
      className={cn(
        'px-2 py-2 font-semibold text-ink',
        side === 'input'
          ? 'min-w-[11rem]'
          : 'min-w-[9rem] border-s border-edge bg-[var(--eh-soft)]/50',
      )}
    >
      <div className="flex items-center justify-between gap-1">
        <span className="flex items-center gap-1 font-mono">
          <Chip tone={side === 'input' ? 'accent' : 'good'} icon={null}>
            {side === 'input' ? 'IN' : 'OUT'}
          </Chip>
          {col}
        </span>
        {removable && (
          <button
            tabIndex={0}
            type="button"
            aria-label={`Remove ${side} column ${col}`}
            className={cn(focusRing, 'rounded-sm p-0.5 text-ink3 hover:text-bad')}
            onClick={onRemove}
          >
            <Trash2Icon aria-hidden="true" className="size-3" />
          </button>
        )}
      </div>
    </th>
  );
}

/** Why the cell above cannot be stored as it stands; nothing when it can. */
function CellProblem({ id, problem }: { readonly id: string; readonly problem: string | null }) {
  if (!problem) return null;
  return (
    <p id={id} className={cn(chromeText.xs, 'm-0 mt-1 max-w-[18rem] text-bad')}>
      {problem.charAt(0).toUpperCase() + problem.slice(1)}
    </p>
  );
}

/** The attributes that mark a cell's input as holding `problem`, said by the element `id`. */
const invalid = (id: string, problem: string | null) =>
  problem ? ({ 'aria-invalid': true, 'aria-describedby': id } as const) : {};

/**
 * The decision table as a spreadsheet: input conditions, output values and a
 * note per rule row, rows that match the test input highlighted, a cell that
 * cannot be stored as it stands said under it, and the controls that add
 * columns and rows.
 */
export function DecisionTableGrid({
  doc,
  matched,
  rowIssues,
  onChange,
}: {
  readonly doc: DecisionTableDoc;
  readonly matched: ReadonlySet<string>;
  readonly rowIssues?: ReadonlyMap<number, readonly LintIssue[]> | undefined;
  readonly onChange: (next: DecisionTableDoc) => void;
}) {
  const gridId = useId();
  const updateRule = (id: string, fn: (row: DecisionRuleRow) => DecisionRuleRow) =>
    onChange({ ...doc, rules: doc.rules.map((r) => (r.id === id ? fn(r) : r)) });

  const moveRule = (index: number, delta: -1 | 1) => {
    const target = index + delta;
    if (target < 0 || target >= doc.rules.length) return;
    const next = [...doc.rules];
    const [item] = next.splice(index, 1);
    if (!item) return;
    next.splice(target, 0, item);
    onChange({ ...doc, rules: next });
  };

  return (
    <ErpStack tight>
      <ErpToolbar
        label="Decision table columns and rows"
        className="rounded-[var(--radius)] border border-edge bg-panel2 p-2.5"
        start={
          <>
            <AddColumn side="input" doc={doc} onChange={onChange} />
            <AddColumn side="output" doc={doc} onChange={onChange} />
          </>
        }
        end={
          <Btn
            size="xs"
            variant="primary"
            icon={<PlusIcon aria-hidden="true" className="size-3" />}
            onClick={() => onChange({ ...doc, rules: [...doc.rules, emptyRule(doc)] })}
          >
            Add rule row
          </Btn>
        }
      />

      <div
        tabIndex={0}
        role="region"
        aria-label="Decision table grid"
        className={cn(
          focusRing,
          'overflow-x-auto rounded-[var(--radius)] border border-edge bg-panel',
        )}
      >
        <table className="w-full border-collapse text-start text-xs" aria-label="Decision rules">
          <thead>
            <tr className="border-b border-edge bg-panel2">
              <th scope="col" className="w-10 px-2 py-2 text-end font-semibold text-ink3">
                #
              </th>
              {doc.inputs.map((col) => (
                <ColumnHeader
                  key={`in:${col}`}
                  side="input"
                  col={col}
                  removable={doc.inputs.length > 1}
                  onRemove={() => onChange(withoutColumn(doc, 'input', col))}
                />
              ))}
              {doc.outputs.map((col) => (
                <ColumnHeader
                  key={`out:${col}`}
                  side="output"
                  col={col}
                  removable={doc.outputs.length > 1}
                  onRemove={() => onChange(withoutColumn(doc, 'output', col))}
                />
              ))}
              <th
                scope="col"
                className="min-w-[8rem] border-s border-edge px-2 py-2 font-semibold text-ink3"
              >
                Note
              </th>
              <th scope="col" className="w-24 px-2 py-2 text-end font-semibold text-ink3">
                Row
              </th>
            </tr>
          </thead>
          <tbody className="divide-y divide-edge">
            {doc.rules.length === 0 ? (
              <tr>
                <td
                  colSpan={doc.inputs.length + doc.outputs.length + 3}
                  className="px-4 py-6 text-center text-ink3"
                >
                  <Table2Icon className="mx-auto mb-1 size-5 opacity-60" aria-hidden="true" />
                  No rules yet — click "Add rule row" or pick a starter above.
                </td>
              </tr>
            ) : (
              doc.rules.map((row, idx) => {
                const hit = matched.has(row.id);
                const issues = rowIssues?.get(idx + 1) ?? [];
                const hasError = issues.some((i) => i.severity === 'error');
                const hasWarn = !hasError && issues.length > 0;
                const issueSummary = issues.map((i) => i.message).join('; ');
                return (
                  <tr
                    key={row.id}
                    className={cn(
                      hasError ? 'bg-badbg/40' : hasWarn ? 'bg-warnbg/35' : hit && 'bg-goodbg/50',
                    )}
                  >
                    <th scope="row" className="erp-num px-2 py-1.5 font-mono text-ink3">
                      {hit && (
                        <>
                          <span
                            aria-hidden="true"
                            className="me-1 inline-block size-1.5 rounded-full bg-good"
                            title="Matches test input"
                          />
                          <span className="sr-only">Matches the test input: </span>
                        </>
                      )}
                      {issues.length > 0 && (
                        <>
                          <span title={issueSummary}>
                            <AlertTriangleIcon
                              aria-hidden="true"
                              className={cn(
                                'me-1 inline-block size-3',
                                hasError ? 'text-bad' : 'text-warn',
                              )}
                            />
                          </span>
                          <span className="sr-only">{issueSummary}: </span>
                        </>
                      )}
                      {idx + 1}
                    </th>
                    {doc.inputs.map((col, at) => {
                      const cell = row.when[col] ?? { op: 'any' as ConditionOp, value: '' };
                      const problem = conditionProblem(cell);
                      const problemId = `${gridId}-${idx}-in-${at}`;
                      return (
                        <td key={col} className="px-1.5 py-1.5 align-top">
                          <div className="flex items-center gap-1">
                            <select
                              aria-label={`Row ${idx + 1} ${col} operator`}
                              className={cn(INPUT_CLS, 'w-20 px-1.5 text-xs')}
                              value={cell.op}
                              onChange={(e) =>
                                updateRule(row.id, (r) => ({
                                  ...r,
                                  when: {
                                    ...r.when,
                                    [col]: { ...cell, op: e.target.value as ConditionOp },
                                  },
                                }))
                              }
                            >
                              {CONDITION_OPS.map((o) => (
                                <option key={o.value} value={o.value}>
                                  {o.label}
                                </option>
                              ))}
                            </select>
                            {cell.op !== 'any' && (
                              <input
                                type="text"
                                aria-label={`Row ${idx + 1} ${col} value`}
                                className={cn(
                                  INPUT_CLS,
                                  'min-w-[5rem] flex-1 font-mono text-xs',
                                  problem && 'border-bad',
                                )}
                                value={cell.value}
                                placeholder={cell.op === 'expr' ? '> credit_limit' : 'value'}
                                {...invalid(problemId, problem)}
                                onChange={(e) =>
                                  updateRule(row.id, (r) => ({
                                    ...r,
                                    when: { ...r.when, [col]: { ...cell, value: e.target.value } },
                                  }))
                                }
                              />
                            )}
                          </div>
                          <CellProblem id={problemId} problem={problem} />
                        </td>
                      );
                    })}
                    {doc.outputs.map((col, at) => {
                      const problem = outputProblem(row.then[col] ?? '');
                      const problemId = `${gridId}-${idx}-out-${at}`;
                      return (
                        <td
                          key={col}
                          className="border-s border-edge bg-[var(--eh-soft)]/25 px-1.5 py-1.5 align-top"
                        >
                          <input
                            type="text"
                            aria-label={`Row ${idx + 1} output ${col}`}
                            className={cn(
                              INPUT_CLS,
                              'w-full font-mono text-xs',
                              problem && 'border-bad',
                            )}
                            value={row.then[col] ?? ''}
                            placeholder="value"
                            {...invalid(problemId, problem)}
                            onChange={(e) =>
                              updateRule(row.id, (r) => ({
                                ...r,
                                then: { ...r.then, [col]: e.target.value },
                              }))
                            }
                          />
                          <CellProblem id={problemId} problem={problem} />
                        </td>
                      );
                    })}
                    <td className="border-s border-edge px-1.5 py-1.5">
                      <input
                        type="text"
                        aria-label={`Row ${idx + 1} note`}
                        className={cn(INPUT_CLS, 'w-full text-xs')}
                        value={row.description ?? ''}
                        placeholder="Description"
                        onChange={(e) =>
                          updateRule(row.id, (r) => ({ ...r, description: e.target.value }))
                        }
                      />
                    </td>
                    <td className="px-1.5 py-1.5 text-end">
                      <div className="inline-flex items-center gap-0.5">
                        <Btn
                          size="xs"
                          variant="quiet"
                          aria-label={`Move row ${idx + 1} up`}
                          disabled={idx === 0}
                          icon={<ArrowUpIcon aria-hidden="true" className="size-3" />}
                          onClick={() => moveRule(idx, -1)}
                        />
                        <Btn
                          size="xs"
                          variant="quiet"
                          aria-label={`Move row ${idx + 1} down`}
                          disabled={idx === doc.rules.length - 1}
                          icon={<ArrowDownIcon aria-hidden="true" className="size-3" />}
                          onClick={() => moveRule(idx, 1)}
                        />
                        <Btn
                          size="xs"
                          variant="quiet"
                          aria-label={`Delete row ${idx + 1}`}
                          icon={<Trash2Icon aria-hidden="true" className="size-3" />}
                          onClick={() =>
                            onChange({ ...doc, rules: doc.rules.filter((r) => r.id !== row.id) })
                          }
                        />
                      </div>
                    </td>
                  </tr>
                );
              })
            )}
          </tbody>
        </table>
      </div>
    </ErpStack>
  );
}
