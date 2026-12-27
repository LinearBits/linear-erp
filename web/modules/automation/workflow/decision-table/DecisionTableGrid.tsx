import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { PlusIcon, Table2Icon } from 'lucide-react';
import { announce, Btn, chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useFocusRescue } from '@erp/components/focusRescue';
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
import { UndoLine } from './UndoLine';

const NO_PROBLEMS: readonly TableProblem[] = [];

interface Choosing {
  readonly side: ColumnSide;
  /** The column that is to read or answer another field. */
  readonly replace?: string | undefined;
}

/**
 * The decision table as a sheet: a column for each field the rule looks at or
 * answers, and a row for each case. Columns are chosen by name, and a cell
 * offers what fits its field. What keeps a cell from being saved, and what the
 * server found, is said at the cell.
 */
export function DecisionTableGrid({
  doc,
  words,
  roles,
  matched,
  problems = NO_PROBLEMS,
  goTo,
  onArrived,
  onChange,
}: {
  readonly doc: DecisionTableDoc;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  /** The rows that decided in the last try. */
  readonly matched?: ReadonlySet<string> | undefined;
  /** What the server found, placed at its cells. */
  readonly problems?: readonly TableProblem[] | undefined;
  /** The problem to move to; `onArrived` clears it. */
  readonly goTo?: TableProblem | null | undefined;
  readonly onArrived?: (() => void) | undefined;
  readonly onChange: (next: DecisionTableDoc) => void;
}) {
  const id = useId();
  const root = useRef<HTMLDivElement>(null);
  const [choosing, setChoosing] = useState<Choosing | null>(null);
  const [removing, setRemoving] = useState<{ side: ColumnSide; field: string } | null>(null);
  // The table before a row was deleted, offered back until something else changes.
  const [deleted, setDeleted] = useState<{
    readonly before: DecisionTableDoc;
    readonly after: DecisionTableDoc;
    readonly row: number;
  } | null>(null);
  const moved = useRef<{ readonly id: string; readonly delta: -1 | 1 } | null>(null);
  const keepFocus = useFocusRescue(root);

  // The browser drops the focus of a row it puts in another place.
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

  const remove = (side: ColumnSide, field: string) => {
    onChange(withoutColumn(doc, side, field));
    announce(`${columnLabel(side, field, words)} was taken out of the table`);
  };
  const choose = (path: string) => {
    if (!choosing) return;
    const { side, replace } = choosing;
    onChange(replace ? withColumnField(doc, side, replace, path) : withColumn(doc, side, path));
    announce(`${columnLabel(side, path, words)} is a column now`);
    setChoosing(null);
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

  return (
    <ErpStack tight>
      <ErpToolbar
        label="Columns and rows"
        start={
          <>
            <Btn size="xs" icon={plus} onClick={() => setChoosing({ side: 'input' })}>
              Add a condition
            </Btn>
            <AddAnswer
              words={words}
              outputs={doc.outputs}
              onAdd={(fields) =>
                onChange(fields.reduce((next, field) => withColumn(next, 'output', field), doc))
              }
              onChoose={() => setChoosing({ side: 'output' })}
            />
          </>
        }
        end={
          <Btn size="xs" variant="primary" icon={plus} onClick={() => onChange(withRow(doc))}>
            Add a row
          </Btn>
        }
      />
      <div
        ref={root}
        tabIndex={0}
        role="region"
        aria-label="Decision table"
        className={cn(
          focusRing,
          'overflow-x-auto rounded-[var(--radius)] border border-edge bg-panel',
        )}
      >
        <table
          aria-label="Rows of the rule"
          className="w-full border-collapse text-start text-xs max-md:block"
        >
          <thead className="border-b border-edge bg-panel2 max-md:block">
            <ColumnGroups conditions={doc.inputs.length} answers={doc.outputs.length} extra={2} />
            <tr className="max-md:flex max-md:flex-wrap">
              <td className="w-10 max-md:hidden" />
              {columns('input')}
              {columns('output')}
              <th
                scope="col"
                className="border-s border-edge px-2 py-1.5 text-start align-bottom font-semibold text-ink2 max-md:hidden"
              >
                Note
              </th>
              <td className="w-28 max-md:hidden" />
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
                      <Btn size="sm" icon={plus} onClick={() => onChange(withRow(doc))}>
                        Add the first row
                      </Btn>
                    }
                  />
                </td>
              </tr>
            ) : (
              doc.rules.map((row, index) => (
                <GridRow
                  key={row.id}
                  id={`${id}-${index}`}
                  doc={doc}
                  row={row}
                  index={index}
                  words={words}
                  roles={roles}
                  decided={matched?.has(row.id) === true}
                  problems={problems.filter((problem) => problem.row === index + 1)}
                  onCondition={(field, cell) => onChange(withCondition(doc, row.id, field, cell))}
                  onAnswer={(field, value) => onChange(withAnswer(doc, row.id, field, value))}
                  onNote={(note) => onChange(withNote(doc, row.id, note))}
                  onMove={(delta) => {
                    moved.current = { id: row.id, delta };
                    onChange(withRowMoved(doc, index, delta));
                  }}
                  onCopy={() => onChange(withRowCopied(doc, index))}
                  onRemove={() => {
                    const after = withoutRow(doc, row.id);
                    setDeleted({ before: doc, after, row: index + 1 });
                    announce(`Row ${index + 1} was deleted`);
                    onChange(after);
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
            onChange(deleted.before);
          }}
        />
      )}
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
        {doc.hitPolicy === 'first'
          ? 'Rows are read from the top, and the first one that fits decides. A row that can be anything in every column fits always, so keep it last.'
          : 'Every row that fits adds its answer.'}
        {words.hook && ' When no row fits, the rule has nothing against it.'}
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
