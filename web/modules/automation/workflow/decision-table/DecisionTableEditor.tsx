import { useEffect, useMemo, useRef, useState } from 'react';
import { BookmarkPlusIcon, SaveIcon, SparklesIcon } from 'lucide-react';
import {
  RecordTemplateDialog,
  type RecordTemplateDialogProps,
} from '@linearbits/shared/templates/ui';
import {
  Btn,
  chromeText,
  cn,
  Field,
  INPUT_CLS,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { countOf } from '@erp/kit/format';
import type { LintIssue } from '../lib/logicStudio';
import { Alert } from '../components/Alert';
import { DecisionTableGrid } from './DecisionTableGrid';
import { jdmToGrid } from './jdm';
import {
  evaluateDecisionTableLocally,
  formulaCells,
  HIT_POLICIES,
  serializeDecisionTableDoc,
  unfinishedCondition,
  type DecisionTableDoc,
  type HitPolicy,
} from './model';
import { ScenarioTest, scenarioInput } from './ScenarioTest';
import { rowsInWords } from './tableInWords';
import { TableStarterSheet } from './TableStarterSheet';
import { useTableStarters, type TableStarter } from './useTableStarters';

type EditorMode = 'grid' | 'json';

const HIT_POLICY_VALUES: ReadonlySet<string> = new Set(HIT_POLICIES.map((p) => p.value));
const isHitPolicy = (value: string): value is HitPolicy => HIT_POLICY_VALUES.has(value);

/**
 * The grid for JSON typed in the JSON view: the grid's own JSON, or a stored
 * decision document the grid can hold. Another document is an error, not an
 * empty grid.
 */
function gridFromJson(text: string): DecisionTableDoc {
  const read = jdmToGrid(JSON.parse(text));
  if (!read.doc) throw new Error(`the grid cannot hold this document, ${read.reason}`);
  return read.doc;
}

/**
 * Interactive spreadsheet-style visual Decision Table editor with typed
 * input/output columns, hit-policy selector, starter templates, instant local
 * dry-run row highlighting, and bidirectional JSON view (the grid's own JSON;
 * what is stored is the rule engine's document, see `jdm.ts`).
 */
export function DecisionTableEditor({
  name,
  onNameChange,
  doc,
  onChange,
  onSave,
  busy,
  saving,
  saveLabel = 'Save decision table',
  onServerEvaluate,
  onJsonPending,
  rowIssues,
}: {
  readonly name: string;
  readonly onNameChange: (next: string) => void;
  readonly doc: DecisionTableDoc;
  readonly onChange: (next: DecisionTableDoc) => void;
  /** Absent for a reader who may not change the rule's tables: the grid is a sandbox then. */
  readonly onSave?: (() => void) | undefined;
  /** Another call of the studio is running: saving waits. */
  readonly busy: boolean;
  /** This table's save is in flight. */
  readonly saving: boolean;
  readonly saveLabel?: string | undefined;
  readonly onServerEvaluate?: ((input: Record<string, unknown>) => Promise<unknown>) | undefined;
  /** JSON typed in the JSON view that does not parse yet (and so is not in `doc`). */
  readonly onJsonPending?: ((pending: boolean) => void) | undefined;
  /** Row-level lint diagnostics keyed by 1-based row number. */
  readonly rowIssues?: ReadonlyMap<number, readonly LintIssue[]> | undefined;
}) {
  const [mode, setMode] = useState<EditorMode>('grid');
  const [rawJson, setRawJson] = useState(() =>
    JSON.stringify(serializeDecisionTableDoc(doc), null, 2),
  );
  const [jsonError, setJsonError] = useState<string | null>(null);
  const settleJson = (error: string | null) => {
    setJsonError(error);
    onJsonPending?.(error !== null);
  };
  useEffect(() => () => onJsonPending?.(false), [onJsonPending]);
  const [testInput, setTestInput] = useState('{\n  "amount": 600,\n  "quantity": 12\n}');
  const parsedTestInput = useMemo(() => scenarioInput(testInput), [testInput]);

  // A formula is the rule engine's to read: a table with one has no dry run here.
  const formulas = useMemo(() => formulaCells(doc), [doc]);
  const localPreview = useMemo(
    () =>
      parsedTestInput && formulas === 0 ? evaluateDecisionTableLocally(doc, parsedTestInput) : null,
    [doc, formulas, parsedTestInput],
  );
  const matchedSet = useMemo(() => new Set(localPreview?.matchedRowIds ?? []), [localPreview]);
  // The cell that kept the JSON view from opening, until the grid is edited again.
  const [unfinished, setUnfinished] = useState<string | null>(null);

  const switchMode = (next: EditorMode) => {
    if (next === 'json') {
      // The grid's JSON cannot write a condition with no value: it would come
      // back as Any, a row that matches everything.
      const blank = unfinishedCondition(doc);
      setUnfinished(blank);
      if (blank !== null) return;
      setRawJson(JSON.stringify(serializeDecisionTableDoc(doc), null, 2));
      settleJson(null);
      setMode('json');
      return;
    }
    try {
      onChange(gridFromJson(rawJson));
      settleJson(null);
      setMode('grid');
    } catch (err) {
      settleJson(err instanceof Error ? err.message : 'Invalid JSON');
    }
  };

  const toast = useToast();
  const starters = useTableStarters();
  const [galleryOpen, setGalleryOpen] = useState(false);
  // The template being saved: the table in the grid, or one of the person's own.
  const [keeping, setKeeping] = useState<Pick<TableStarter, 'payload'> & Partial<TableStarter>>();

  const live = useRef(true);
  useEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
    };
  }, []);

  const show = (next: { doc: DecisionTableDoc; scenario: string }) => {
    onChange(next.doc);
    setUnfinished(null);
    setTestInput(next.scenario);
    setRawJson(JSON.stringify(serializeDecisionTableDoc(next.doc), null, 2));
    settleJson(null);
  };

  const applyStarter = (starter: TableStarter) => {
    const before = { doc, scenario: testInput, name };
    if (!name.trim()) onNameChange(starter.title);
    show(starter.payload);
    starters.view.library.markUsed(starter.id);
    setGalleryOpen(false);
    toast.push(`${starter.title} is in the grid.`, 'success', {
      label: 'Undo',
      onClick: () => {
        // Another table may be in the editor by now: this grid is gone then.
        if (!live.current) return;
        onNameChange(before.name);
        show(before);
      },
    });
  };

  const keep: RecordTemplateDialogProps['onSave'] = ({ title, keys }) => {
    if (!keeping) return;
    if (!keys.includes('rows')) throw new Error('Keep the rows. A table template is made of them.');
    const { id, description, category, payload } = keeping;
    starters.view.library.save({
      id,
      title,
      description,
      category,
      payload: { ...payload, scenario: keys.includes('scenario') ? payload.scenario : '{}' },
    });
    toast.push(`${title} is in your ready tables.`, 'success');
  };

  return (
    <ErpStack tight>
      <ErpToolbar
        label="Decision table settings"
        align="end"
        start={
          <>
            <Field label="Table name" required className="min-w-[min(14rem,100%)] flex-1" dense>
              <TextInput
                value={name}
                placeholder="Volume discount tiers"
                onChange={(e) => onNameChange(e.target.value)}
              />
            </Field>
            <Field label="Hit policy" className="w-44" dense>
              <select
                className={cn(INPUT_CLS, 'erp-select')}
                value={doc.hitPolicy}
                onChange={(e) => {
                  if (isHitPolicy(e.target.value)) onChange({ ...doc, hitPolicy: e.target.value });
                }}
              >
                {HIT_POLICIES.map((p) => (
                  <option key={p.value} value={p.value}>
                    {p.label}
                  </option>
                ))}
              </select>
            </Field>
          </>
        }
        end={
          <>
            <Segments<EditorMode>
              label="Editor view"
              value={mode}
              onChange={switchMode}
              options={[
                { value: 'grid', label: 'Visual grid' },
                { value: 'json', label: 'JSON' },
              ]}
            />
            {onSave && (
              <Btn
                variant="primary"
                icon={<SaveIcon aria-hidden="true" className="size-3.5" />}
                disabled={(busy && !saving) || !name.trim() || jsonError !== null}
                loading={saving}
                onClick={onSave}
              >
                {saving ? 'Saving…' : saveLabel}
              </Btn>
            )}
          </>
        }
      />

      <div className="flex flex-wrap items-center gap-1.5">
        <Btn
          size="xs"
          variant="ghost"
          icon={<SparklesIcon className="size-3" aria-hidden="true" />}
          onClick={() => setGalleryOpen(true)}
        >
          Ready tables
        </Btn>
        <Btn
          size="xs"
          variant="quiet"
          icon={<BookmarkPlusIcon className="size-3" aria-hidden="true" />}
          disabled={jsonError !== null}
          onClick={() =>
            setKeeping({ title: name.trim(), payload: { doc, scenario: testInput.trim() || '{}' } })
          }
        >
          Save as template
        </Btn>
      </div>

      {mode === 'json' ? (
        <Field
          label="Decision table JSON"
          dense
          error={jsonError && `Invalid JSON document: ${jsonError}`}
        >
          <TextArea
            rows={12}
            spellCheck={false}
            value={rawJson}
            className="font-mono text-xs"
            onChange={(e) => {
              const next = e.target.value;
              setRawJson(next);
              try {
                onChange(gridFromJson(next));
                settleJson(null);
              } catch (err) {
                settleJson(err instanceof Error ? err.message : 'Invalid JSON');
              }
            }}
          />
        </Field>
      ) : (
        <>
          {unfinished && (
            <Alert tone="bad">
              {unfinished} has a condition with no value, which the JSON view cannot show. Add the
              value, or set the condition to Any, then open the JSON view.
            </Alert>
          )}
          <DecisionTableGrid
            doc={doc}
            matched={matchedSet}
            rowIssues={rowIssues}
            onChange={(next) => {
              setUnfinished(null);
              onChange(next);
            }}
          />
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            A value reads as a number, true, false or null when it is one, and as text otherwise.
            Values match exactly, so the text Gold is not gold and the number 15 is not the text
            &quot;15&quot;. Put text in double quotes to keep it as typed, as in &quot;15&quot; or
            &quot;&quot; for empty text. A formula of the rule engine goes in a condition set to
            formula, or in an output after an equals sign, as in = amount * 0.02; it is stored as
            typed.
          </p>
          <details className={chromeText.sm}>
            <summary className="cursor-pointer font-medium text-ink2">
              Read this table in plain words
            </summary>
            <ol className="m-0 mt-1.5 flex list-decimal flex-col gap-1 ps-5 text-ink2">
              {rowsInWords(doc).map((row, index) => (
                <li key={doc.rules[index]?.id ?? index}>{row}</li>
              ))}
            </ol>
          </details>
        </>
      )}

      <ScenarioTest
        value={testInput}
        onChange={setTestInput}
        summary={
          formulas > 0
            ? 'No instant preview'
            : `Instant preview (${countOf(localPreview?.matchedRowIds.length ?? 0, 'row')} matched)`
        }
        preview={
          formulas > 0
            ? onServerEvaluate
              ? `// This table has ${countOf(formulas, 'formula cell')}, which only the rule engine reads.\n// Click "Evaluate on server" to test your current draft.`
              : `// This table has ${countOf(formulas, 'formula cell')}, which only the rule engine reads.\n// Save the table, then evaluate it on the server.`
            : JSON.stringify(localPreview?.outputs ?? [], null, 2)
        }
        onServerEvaluate={onServerEvaluate}
      />
      <TableStarterSheet
        open={galleryOpen}
        starters={starters}
        onClose={() => setGalleryOpen(false)}
        onPick={applyStarter}
        onEdit={setKeeping}
      />
      {keeping && (
        <RecordTemplateDialog
          open
          noun="decision table"
          suggestedTitle={keeping.title ?? ''}
          fields={[
            {
              key: 'rows',
              label: 'Columns and rows',
              display: countOf(keeping.payload.doc.rules.length, 'row'),
              keep: true,
            },
            {
              key: 'scenario',
              label: 'Test scenario',
              display: keeping.payload.scenario.replace(/\s+/g, ' '),
              keep: true,
            },
          ]}
          onSave={keep}
          onClose={() => setKeeping(undefined)}
        />
      )}
    </ErpStack>
  );
}
