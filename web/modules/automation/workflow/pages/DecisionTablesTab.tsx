import { useMemo, type Ref } from 'react';
import { GitForkIcon, PlusIcon, Table2Icon, Trash2Icon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import { ErpSection, SplitView } from '@erp/components/PageKit';
import { DecisionGraphEditor } from '../decision-graph/DecisionGraphEditor';
import { isTreeDocument, type DecisionGraph } from '../decision-graph/graph';
import { DecisionTableEditor } from '../decision-table/DecisionTableEditor';
import type { DecisionTableDoc } from '../decision-table/model';
import { StoredTableView } from '../decision-table/StoredTableView';
import type { LockedTable } from '../decision-table/useTableDraft';
import type { DecisionTableRow, DecisionTableState, LintIssue } from '../lib/logicStudio';
import { ReadGate, type ReadState } from '../components/ReadGate';

const TABLE_STATES: Readonly<
  Record<DecisionTableState, { readonly label: string; readonly tone: 'good' | 'warn' | 'muted' }>
> = {
  published: { label: 'Published', tone: 'good' },
  changed: { label: 'Unpublished changes', tone: 'warn' },
  draft: { label: 'Draft', tone: 'muted' },
};

export function DecisionTablesTab({
  session,
  tables,
  read,
  editingId,
  name,
  doc,
  locked,
  readOnly = false,
  busy,
  saving,
  onSelect,
  onNew,
  onDelete,
  onNameChange,
  onDocChange,
  onSave,
  onServerEvaluate,
  onJsonPending,
  listRef,
  newRef,
  graph = null,
  onGraphChange,
  onNewTree,
  onToTree,
  onEvaluateDraft,
  scenario = {},
  inputFields,
  outputFields,
  rowIssues,
}: {
  /** Changes whenever another table (or a new one) is loaded into the editor. */
  readonly session: number;
  /** Undefined until the rule's tables are read. */
  readonly tables: readonly DecisionTableRow[] | undefined;
  readonly read: ReadState;
  readonly editingId: string;
  readonly name: string;
  readonly doc: DecisionTableDoc;
  /** Set when the saved table in the editor is one the grid cannot show. */
  readonly locked: LockedTable | null;
  /** The caller may read the rule's tables but not change them. */
  readonly readOnly?: boolean | undefined;
  readonly busy: boolean;
  /** This table's save is in flight. */
  readonly saving: boolean;
  readonly onSelect: (table: DecisionTableRow) => void;
  readonly onNew: () => void;
  readonly onDelete: (table: DecisionTableRow) => void;
  readonly onNameChange: (name: string) => void;
  readonly onDocChange: (doc: DecisionTableDoc) => void;
  readonly onSave: () => void;
  readonly onServerEvaluate?: ((input: Record<string, unknown>) => Promise<unknown>) | undefined;
  readonly onJsonPending: (pending: boolean) => void;
  /** The saved-tables list, for keeping focus in it when a table is deleted. */
  readonly listRef?: Ref<HTMLDivElement> | undefined;
  /** The inspector's New button, where focus lands once no table is left. */
  readonly newRef?: Ref<HTMLButtonElement> | undefined;
  /** The decision tree in the editor, when the table being edited is one. */
  readonly graph?: DecisionGraph | null | undefined;
  readonly onGraphChange?: ((graph: DecisionGraph) => void) | undefined;
  readonly onNewTree?: (() => void) | undefined;
  /** Turns the table in the grid into a tree of the same table. */
  readonly onToTree?: (() => void) | undefined;
  /** Decides a scenario on the tree as drawn, with its trace; absent, scenarios cannot run. */
  readonly onEvaluateDraft?:
    | ((content: unknown, input: Record<string, unknown>) => Promise<unknown>)
    | undefined;
  /** A request the rule accepts, to start a scenario from. */
  readonly scenario?: Readonly<Record<string, unknown>> | undefined;
  readonly inputFields?: readonly string[] | undefined;
  readonly outputFields?: readonly string[] | undefined;
  /** Row-level lint diagnostics keyed by 1-based row number. */
  readonly rowIssues?: ReadonlyMap<number, readonly LintIssue[]> | undefined;
}) {
  const trees = useMemo(
    () => new Set((tables ?? []).filter((t) => isTreeDocument(t.content)).map((t) => t.id)),
    [tables],
  );
  const savedTables = (
    <div ref={listRef}>
      <ReadGate
        read={read}
        ready={tables !== undefined}
        what="the saved tables"
        className="m-[var(--erp-panel-pad,0.75rem)]"
      >
        {!tables || tables.length === 0 ? (
          <EmptyState
            className="py-6"
            icon={<Table2Icon />}
            title="No tables yet"
            hint="Build one in the visual grid, then create it."
          />
        ) : (
          <ul className="m-0 list-none divide-y divide-edge p-0" aria-label="Saved decision tables">
            {tables.map((table) => {
              const label = table.name || table.id;
              const current = editingId === table.id;
              return (
                <li
                  key={table.id}
                  data-row-key={table.id}
                  className={cn(
                    'flex items-center justify-between gap-2 px-3 py-2',
                    current && 'bg-[var(--eh-soft)]',
                  )}
                >
                  <button
                    tabIndex={0}
                    type="button"
                    aria-pressed={current}
                    className={cn(focusRing, 'min-w-0 flex-1 rounded-sm text-start')}
                    onClick={() => onSelect(table)}
                  >
                    <span className={cn(chromeText.sm, 'block truncate font-medium text-ink')}>
                      {label}
                    </span>
                    <span className="flex flex-wrap items-center gap-1">
                      <Chip tone={TABLE_STATES[table.state].tone} icon={null}>
                        {TABLE_STATES[table.state].label}
                      </Chip>
                      {trees.has(table.id) && (
                        <Chip
                          tone="muted"
                          icon={<GitForkIcon aria-hidden="true" className="size-3" />}
                        >
                          Tree
                        </Chip>
                      )}
                    </span>
                  </button>
                  {!readOnly && (
                    <Btn
                      size="xs"
                      variant="quiet"
                      aria-label={`Delete ${label}`}
                      title="Delete"
                      disabled={busy}
                      icon={<Trash2Icon aria-hidden="true" className="size-3" />}
                      onClick={() => onDelete(table)}
                    />
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </ReadGate>
    </div>
  );

  return (
    <SplitView
      inspectorTitle="Saved tables"
      inspector={savedTables}
      inspectorActions={
        readOnly ? undefined : (
          <>
            <Btn
              ref={newRef}
              size="xs"
              variant="ghost"
              icon={<PlusIcon aria-hidden="true" className="size-3" />}
              onClick={onNew}
            >
              New
            </Btn>
            {onNewTree && (
              <Btn
                size="xs"
                variant="ghost"
                icon={<GitForkIcon aria-hidden="true" className="size-3" />}
                onClick={onNewTree}
              >
                New tree
              </Btn>
            )}
          </>
        )
      }
      prefKey="saved-tables"
      width="17rem"
      inspectorResetKeys={[session]}
    >
      <ErpSection
        id="table-editor"
        title={
          editingId
            ? `${locked || readOnly ? 'Viewing' : 'Editing'}${graph ? ' tree' : ''}: ${name || editingId}`
            : graph
              ? 'New decision tree'
              : 'New decision table'
        }
        collapsible={false}
        resetKeys={[session]}
        landmark
        padded
        actions={
          !graph && !locked && !readOnly && onToTree ? (
            <Btn
              size="xs"
              variant="ghost"
              icon={<GitForkIcon aria-hidden="true" className="size-3" />}
              onClick={onToTree}
              title="Put this table in a decision tree, to add switches and more tables around it"
            >
              Turn into a tree
            </Btn>
          ) : undefined
        }
      >
        {graph && onGraphChange ? (
          <DecisionGraphEditor
            key={session}
            name={name}
            onNameChange={onNameChange}
            graph={graph}
            onChange={onGraphChange}
            readOnly={readOnly}
            onSave={readOnly ? undefined : onSave}
            busy={busy}
            saving={saving}
            saveLabel={editingId ? 'Update tree' : 'Create tree'}
            initialScenario={scenario}
            inputFields={inputFields}
            outputFields={outputFields}
            onEvaluate={onEvaluateDraft}
          />
        ) : locked ? (
          <StoredTableView key={session} locked={locked} onServerEvaluate={onServerEvaluate} />
        ) : (
          <DecisionTableEditor
            key={session}
            name={name}
            onNameChange={onNameChange}
            doc={doc}
            onChange={onDocChange}
            onSave={readOnly ? undefined : onSave}
            busy={busy}
            saving={saving}
            saveLabel={editingId ? 'Update table' : 'Create table'}
            onServerEvaluate={onServerEvaluate}
            onJsonPending={onJsonPending}
            rowIssues={rowIssues}
          />
        )}
      </ErpSection>
    </SplitView>
  );
}
