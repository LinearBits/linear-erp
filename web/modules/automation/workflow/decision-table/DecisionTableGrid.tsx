import {
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import {
  Maximize2Icon,
  Minimize2Icon,
  PlusIcon,
  Redo2Icon,
  Rows3Icon,
  Table2Icon,
  Undo2Icon,
} from 'lucide-react';
import { announce, Btn, chromeText, cn, EmptyState, focusRing, useToast } from '@linearbits/sdk/ui';
import { SearchField } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useFocusRescue } from '@erp/components/focusRescue';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { countOf } from '@erp/kit/format';
import type { RuleOption, RuleVocabulary } from '../lib/ruleFields';
import { FieldChooserSheet } from './FieldChooserSheet';
import { AddAnswer, ColumnGroups, ColumnHead, columnLabel } from './GridColumns';
import { goToProblem } from './gridCells';
import {
  columnsOn,
  filledCells,
  withAnswer,
  withColumn,
  withColumnField,
  withCondition,
  withNote,
  withoutColumn,
  withoutRow,
  withRow,
  withRowCopied,
  withRowMoved,
  type ColumnSide,
} from './gridEdit';
import { GridRow } from './GridRow';
import type { DecisionTableDoc } from './model';
import type { TableProblem } from './problems';
import { TableCsvSheet } from './TableCsvSheet';
import { TableHealthBar } from './TableHealthBar';
import { TableBulkBar, TableToolsMenu } from './TableToolsMenu';
import {
  analyzeTable,
  rowMatchesQuery,
  tableToCsv,
  tableToMarkdown,
  withBulkDeleted,
  withBulkDuplicated,
  withCatchAllRow,
  withRowInsertedAfter,
  withRowsOrderedSpecificFirst,
} from './tableInsights';
import { UndoLine } from './UndoLine';

const NO_PROBLEMS: readonly TableProblem[] = [];

interface Choosing {
  readonly side: ColumnSide;
  readonly replace?: string | undefined;
}

function downloadText(filename: string, content: string, mime: string) {
  const blob = new Blob([content], { type: mime });
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  link.click();
  URL.revokeObjectURL(url);
}

/**
 * Compact decision table editor with row filtering, density toggle, multi-step
 * undo/redo, live health analyzer, catch-all/order helpers, CSV import/export,
 * Markdown copy, bulk row actions, insert-below, keyboard reorder, and matched-row jump.
 */
export function DecisionTableGrid({
  doc,
  words,
  roles,
  matched,
  problems = NO_PROBLEMS,
  goTo,
  extraActions,
  onArrived,
  onChange,
}: {
  readonly doc: DecisionTableDoc;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly matched?: ReadonlySet<string> | undefined;
  readonly problems?: readonly TableProblem[] | undefined;
  readonly goTo?: TableProblem | null | undefined;
  readonly extraActions?: ReactNode;
  readonly onArrived?: (() => void) | undefined;
  readonly onChange: (next: DecisionTableDoc) => void;
}) {
  const id = useId();
  const toast = useToast();
  const root = useRef<HTMLDivElement>(null);
  const [choosing, setChoosing] = useState<Choosing | null>(null);
  const [removing, setRemoving] = useState<{ side: ColumnSide; field: string } | null>(null);
  const [csvOpen, setCsvOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [compact, setCompact] = useScreenPref<boolean>('table-compact', true);
  const [wide, setWide] = useState(false);
  const [selected, setSelected] = useState<ReadonlySet<string>>(() => new Set());
  const [past, setPast] = useState<readonly DecisionTableDoc[]>([]);
  const [future, setFuture] = useState<readonly DecisionTableDoc[]>([]);
  const [deleted, setDeleted] = useState<{
    readonly before: DecisionTableDoc;
    readonly after: DecisionTableDoc;
    readonly row: number;
  } | null>(null);
  const moved = useRef<{ readonly id: string; readonly delta: -1 | 1 } | null>(null);
  const keepFocus = useFocusRescue(root);

  const commit = (next: DecisionTableDoc) => {
    if (next === doc) return;
    setPast((prev) => [...prev.slice(-24), doc]);
    setFuture([]);
    onChange(next);
  };
  const undo = () => {
    const previous = past.at(-1);
    if (!previous) return;
    setPast((prev) => prev.slice(0, -1));
    setFuture((prev) => [doc, ...prev.slice(0, 24)]);
    onChange(previous);
  };
  const redo = () => {
    const next = future[0];
    if (!next) return;
    setFuture((prev) => prev.slice(1));
    setPast((prev) => [...prev.slice(-24), doc]);
    onChange(next);
  };

  useLayoutEffect(() => {
    const move = moved.current;
    if (!move) return;
    moved.current = null;
    const row = [...(root.current?.querySelectorAll<HTMLElement>('[data-row-key]') ?? [])].find(
      (el) => el.dataset['rowKey'] === move.id,
    );
    const button = (delta: number) =>
      row?.querySelector<HTMLButtonElement>(`[data-move="${delta}"]:not(:disabled)`);
    (button(move.delta) ?? button(-move.delta))?.focus();
  }, [doc.rules]);

  useEffect(() => {
    if (!goTo || !root.current) return;
    goToProblem(root.current, goTo);
    onArrived?.();
  }, [goTo, onArrived]);

  const insights = useMemo(() => analyzeTable(doc), [doc]);
  const visibleRows = useMemo(
    () =>
      doc.rules
        .map((row, index) => ({ row, index }))
        .filter(({ row }) => rowMatchesQuery(doc, row, words, query)),
    [doc, query, words],
  );
  const matchedIndex = useMemo(() => {
    if (!matched || matched.size === 0) return null;
    const idx = doc.rules.findIndex((row) => matched.has(row.id));
    return idx >= 0 ? idx : null;
  }, [doc.rules, matched]);
  const liveSelected = useMemo(
    () => new Set([...selected].filter((rowId) => doc.rules.some((r) => r.id === rowId))),
    [doc.rules, selected],
  );

  const remove = (side: ColumnSide, field: string) => {
    commit(withoutColumn(doc, side, field));
    announce(`${columnLabel(side, field, words)} was taken out of the table`);
  };
  const choose = (path: string) => {
    if (!choosing) return;
    const { side, replace } = choosing;
    commit(replace ? withColumnField(doc, side, replace, path) : withColumn(doc, side, path));
    announce(`${columnLabel(side, path, words)} is a column now`);
    setChoosing(null);
  };
  const jumpToMatched = () => {
    if (matchedIndex === null) return;
    setQuery('');
    requestAnimationFrame(() => {
      const target = root.current?.querySelector<HTMLElement>(
        `[data-row-key="${doc.rules[matchedIndex]!.id}"]`,
      );
      target?.scrollIntoView?.({ block: 'center', behavior: 'smooth' });
    });
  };
  const copyMarkdown = async () => {
    try {
      await navigator.clipboard.writeText(tableToMarkdown(doc, words));
      toast.push('Copied table as Markdown.', 'success');
    } catch {
      toast.push('Could not access clipboard.', 'error');
    }
  };
  const toggleAllVisible = (checked: boolean) => {
    setSelected((prev) => {
      const next = new Set(prev);
      for (const { row } of visibleRows) {
        if (checked) next.add(row.id);
        else next.delete(row.id);
      }
      return next;
    });
  };

  const columns = (side: ColumnSide) =>
    columnsOn(doc, side).map((field, index) => (
      <ColumnHead
        key={`${side}:${field}`}
        side={side}
        field={field}
        first={index === 0}
        words={words}
        onReplace={() => setChoosing({ side, replace: field })}
        onRemove={
          columnsOn(doc, side).length > 1 || (side === 'input' && doc.outputs.length > 0)
            ? () => {
                if (filledCells(doc, side, field) > 0) setRemoving({ side, field });
                else remove(side, field);
              }
            : undefined
        }
      />
    ));
  const plus = <PlusIcon aria-hidden="true" className="size-3" />;
  const filled = removing ? filledCells(doc, removing.side, removing.field) : 0;
  const allVisibleSelected =
    visibleRows.length > 0 && visibleRows.every(({ row }) => liveSelected.has(row.id));

  return (
    <ErpStack
      tight
      className={cn(
        wide &&
          'fixed inset-3 z-[var(--z-modal,100)] overflow-y-auto rounded-[var(--radius)] border border-edge bg-panel p-4 shadow-2xl',
      )}
    >
      <ErpToolbar
        label="Columns and rows"
        start={
          <>
            <SearchField
              label="Filter rows"
              placeholder="Filter rows…"
              value={query}
              onChange={setQuery}
              onClear={() => setQuery('')}
              className="w-44"
            />
            <Btn size="xs" icon={plus} onClick={() => commit(withRow(doc))}>
              Add a row
            </Btn>
            <Btn
              size="xs"
              variant="ghost"
              icon={plus}
              onClick={() => setChoosing({ side: 'input' })}
            >
              Add a condition
            </Btn>
            <AddAnswer
              words={words}
              outputs={doc.outputs}
              onAdd={(fields) =>
                commit(fields.reduce((next, field) => withColumn(next, 'output', field), doc))
              }
              onChoose={() => setChoosing({ side: 'output' })}
            />
            {extraActions}
          </>
        }
        end={
          <div className="flex flex-wrap items-center gap-1">
            <Btn
              size="xs"
              variant="quiet"
              disabled={past.length === 0}
              aria-label="Undo table change"
              title="Undo"
              icon={<Undo2Icon className="size-3" aria-hidden="true" />}
              onClick={undo}
            />
            <Btn
              size="xs"
              variant="quiet"
              disabled={future.length === 0}
              aria-label="Redo table change"
              title="Redo"
              icon={<Redo2Icon className="size-3" aria-hidden="true" />}
              onClick={redo}
            />
            <Btn
              size="xs"
              variant="quiet"
              aria-label={compact ? 'Switch to comfortable density' : 'Switch to compact density'}
              title={compact ? 'Comfortable rows' : 'Compact rows'}
              icon={<Rows3Icon className="size-3" aria-hidden="true" />}
              onClick={() => setCompact(!compact)}
            />
            <Btn
              size="xs"
              variant="quiet"
              aria-label={wide ? 'Exit focus mode' : 'Expand table view'}
              title={wide ? 'Exit focus mode' : 'Focus mode'}
              icon={
                wide ? (
                  <Minimize2Icon className="size-3" aria-hidden="true" />
                ) : (
                  <Maximize2Icon className="size-3" aria-hidden="true" />
                )
              }
              onClick={() => setWide((v) => !v)}
            />
            <TableToolsMenu
              onAddCatchAll={() => commit(withCatchAllRow(doc))}
              onTightenOrder={() => commit(withRowsOrderedSpecificFirst(doc))}
              onCopyMarkdown={() => void copyMarkdown()}
              onExportCsv={() =>
                downloadText('decision-table.csv', tableToCsv(doc), 'text/csv;charset=utf-8')
              }
              onImportCsv={() => setCsvOpen(true)}
            />
          </div>
        }
      />

      <TableBulkBar
        count={liveSelected.size}
        onDuplicate={() => {
          commit(withBulkDuplicated(doc, liveSelected));
          setSelected(new Set());
        }}
        onDelete={() => {
          commit(withBulkDeleted(doc, liveSelected));
          setSelected(new Set());
        }}
        onClear={() => setSelected(new Set())}
      />

      <TableHealthBar
        insights={insights}
        rowCount={doc.rules.length}
        matchedIndex={matchedIndex}
        onJumpMatched={jumpToMatched}
        onAddCatchAll={() => commit(withCatchAllRow(doc))}
        onTightenOrder={() => commit(withRowsOrderedSpecificFirst(doc))}
      />

      <div
        ref={root}
        tabIndex={0}
        role="region"
        aria-label="Decision table"
        onKeyDown={(event) => {
          if (!(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== 'z') return;
          if ((event.target as HTMLElement | null)?.closest('input, textarea, select')) return;
          event.preventDefault();
          if (event.shiftKey) redo();
          else undo();
        }}
        className={cn(
          focusRing,
          'overflow-x-auto rounded-[var(--radius)] border border-edge bg-panel',
        )}
      >
        <table
          aria-label="Rows of the rule"
          className="w-full border-collapse text-start text-xs max-md:block"
        >
          <thead className="sticky top-0 z-[2] border-b border-edge bg-panel2 max-md:block">
            <ColumnGroups conditions={doc.inputs.length} answers={doc.outputs.length} extra={2} />
            <tr className="max-md:flex max-md:flex-wrap">
              <td className="w-16 px-2 py-1.5 max-md:hidden">
                {visibleRows.length > 0 && (
                  <input
                    type="checkbox"
                    aria-label="Select all visible rows"
                    checked={allVisibleSelected}
                    onChange={(event) => toggleAllVisible(event.target.checked)}
                    className="size-3.5 rounded border-edge accent-accent"
                  />
                )}
              </td>
              {columns('input')}
              {columns('output')}
              <th
                scope="col"
                className="border-s border-edge px-2 py-1.5 text-start align-bottom font-semibold text-ink2 max-md:hidden"
              >
                Note
              </th>
              <td className="w-32 max-md:hidden" />
            </tr>
          </thead>
          <tbody className="divide-y divide-edge max-md:block">
            {doc.rules.length === 0 ? (
              <tr className="max-md:block">
                <td
                  colSpan={doc.inputs.length + doc.outputs.length + 3}
                  className="px-4 py-4 max-md:block"
                >
                  <EmptyState
                    icon={<Table2Icon />}
                    title="No rows yet"
                    hint="A row says what must be so, and what then happens."
                    action={
                      <Btn size="sm" icon={plus} onClick={() => commit(withRow(doc))}>
                        Add the first row
                      </Btn>
                    }
                  />
                </td>
              </tr>
            ) : visibleRows.length === 0 ? (
              <tr className="max-md:block">
                <td
                  colSpan={doc.inputs.length + doc.outputs.length + 3}
                  className="px-4 py-6 text-center text-xs text-ink3"
                >
                  No rows match “{query}”.{' '}
                  <button
                    tabIndex={0}
                    type="button"
                    className="font-medium text-accent underline"
                    onClick={() => setQuery('')}
                  >
                    Clear filter
                  </button>
                </td>
              </tr>
            ) : (
              visibleRows.map(({ row, index }) => (
                <GridRow
                  key={row.id}
                  id={`${id}-${index}`}
                  doc={doc}
                  row={row}
                  index={index}
                  words={words}
                  roles={roles}
                  decided={matched?.has(row.id) === true}
                  compact={compact}
                  selected={liveSelected.has(row.id)}
                  duplicate={insights.duplicateRowIds.has(row.id)}
                  shadowed={insights.shadowedRowIds.has(row.id)}
                  problems={problems.filter((problem) => problem.row === index + 1)}
                  onSelect={(checked) =>
                    setSelected((prev) => {
                      const next = new Set(prev);
                      if (checked) next.add(row.id);
                      else next.delete(row.id);
                      return next;
                    })
                  }
                  onCondition={(field, cell) => commit(withCondition(doc, row.id, field, cell))}
                  onAnswer={(field, value) => commit(withAnswer(doc, row.id, field, value))}
                  onNote={(note) => commit(withNote(doc, row.id, note))}
                  onMove={(delta) => {
                    moved.current = { id: row.id, delta };
                    commit(withRowMoved(doc, index, delta));
                  }}
                  onInsertBelow={() => commit(withRowInsertedAfter(doc, index))}
                  onCopy={() => commit(withRowCopied(doc, index))}
                  onRemove={() => {
                    const after = withoutRow(doc, row.id);
                    setDeleted({ before: doc, after, row: index + 1 });
                    announce(`Row ${index + 1} was deleted`);
                    commit(after);
                  }}
                />
              ))
            )}
          </tbody>
        </table>
      </div>
      {deleted?.after === doc && (
        <UndoLine
          text={`Row ${deleted.row} was deleted.`}
          onUndo={() => {
            keepFocus();
            commit(deleted.before);
          }}
        />
      )}
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
        {query.trim()
          ? `Showing ${visibleRows.length} of ${countOf(doc.rules.length, 'row')} · `
          : ''}
        {doc.hitPolicy === 'first'
          ? 'First matching row from the top decides (keep fallback row last).'
          : 'Every matching row adds its answer.'}
        {words.hook && ' When no row fits, the rule allows it.'}
      </p>
      {choosing && (
        <FieldChooserSheet
          open
          side={choosing.side}
          words={words}
          used={columnsOn(doc, choosing.side)}
          replace={choosing.replace}
          onChoose={choose}
          onClose={() => setChoosing(null)}
        />
      )}
      <TableCsvSheet
        open={csvOpen}
        doc={doc}
        onImport={(next, count) => {
          commit(next);
          toast.push(`Imported ${countOf(count, 'row')}.`, 'success');
        }}
        onClose={() => setCsvOpen(false)}
      />
      <ConfirmDialog
        open={removing !== null}
        title={
          removing ? `Remove the column ${columnLabel(removing.side, removing.field, words)}?` : ''
        }
        body={`What ${countOf(filled, 'row')} ${filled === 1 ? 'says' : 'say'} in this column goes with it.`}
        confirmLabel="Remove the column"
        tone="danger"
        onConfirm={() => {
          if (removing) remove(removing.side, removing.field);
          setRemoving(null);
        }}
        onClose={() => setRemoving(null)}
      />
    </ErpStack>
  );
}
