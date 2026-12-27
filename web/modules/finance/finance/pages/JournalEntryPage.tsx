import { useEffect, useId, useMemo, useRef, useState, type MouseEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  BookOpenTextIcon,
  FilePlus2Icon,
  NotebookPenIcon,
  SendIcon,
  SparklesIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { getEntity, listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { AttachmentsPanel } from '@erp/components/AttachmentsPanel';
import { ButtonLink } from '@erp/components/ButtonLink';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { ErpEmpty, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { JOURNAL_TYPES, journalsSurface } from '../surfaces/ledgerSurfaces';
import { currencyDecimals } from '../lib/bankStatement';
import {
  accountRefs,
  emptyLine,
  groupAccountRefs,
  journalContent,
  journalSignature,
  journalTotals,
  journalViewRows,
  lineProblems,
  linesFromEntries,
  parseAmount,
  type JournalLineDraft,
} from '../lib/journalDraft';
import {
  applyJournalPreset,
  JOURNAL_STARTER_PRESETS,
  type JournalStarterPreset,
} from '../lib/journalPresets';
import { spreadPlan } from '../lib/journalSchedule';
import { financePath } from '../lib/links';
import { sourceDocumentLink } from '../lib/sourceDocs';
import { JournalLinesEditor, JournalLinesView } from '../components/JournalLines';
import { JournalHeaderFields, JournalMeta, type JournalHeader } from '../components/JournalParts';
import {
  JournalScheduleFields,
  JournalScheduleSection,
  SpreadFields,
} from '../components/JournalSchedule';
import { Notice } from '../components/Notice';
import { PanelSkeleton } from '../components/ReportParts';
import { useAccounts } from '../components/useAccounts';
import { useCostCenters } from '../components/useCostCenters';
import { useJournalActions } from '../components/useJournalActions';
import { useJournalSchedule } from '../components/useJournalSchedule';

const STATUS_OPTIONS: readonly ErpFieldOption[] =
  journalsSurface.fields.find((f) => f.key === 'status')?.options ?? [];
const TYPE_LABELS = new Map(JOURNAL_TYPES.map((o) => [o.value, o.label]));
const MANUAL_TYPES = [
  { value: 'general', label: 'General' },
  { value: 'adjustment', label: 'Adjustment' },
] as const;
const LEDGER_FIELDS = [
  'account_id',
  'cost_center_id',
  'debit',
  'credit',
  'notes',
  'description',
  'transaction_date',
];

const text = (record: ErpRecord | undefined, key: string): string => {
  const value = record?.[key];
  return typeof value === 'string' ? value : '';
};

function headerOf(record: ErpRecord | undefined, today: string): JournalHeader {
  return {
    journal_date: text(record, 'journal_date').slice(0, 10) || today,
    description: text(record, 'description'),
    reference_number: text(record, 'reference_number'),
    type: text(record, 'journal_type') || 'general',
  };
}

/**
 * Writes a manual journal: debit and credit lines on any accounts with a live
 * check that they balance, saved as a draft and posted (`postJournal`). A
 * journal that is no longer a draft opens read-only, line by line, with the
 * document that posted it.
 */
export default function JournalEntryPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const decimals = currencyDecimals(currency);
  const money = (value: number) => formatMoney(value, currency);
  const errorId = useId();
  const navigate = useNavigate();
  const editorRef = useRef<HTMLElement>(null);
  const [journalId, setJournalId] = useQueryParam('id', '');
  const today = localIsoDay();
  const canWrite = can('journalentry:create');

  const emptyProblems = useMemo<ReadonlyMap<string, string>>(() => new Map(), []);
  const accounts = useAccounts();
  const costCenters = useCostCenters();
  const journal = useErpResource<ErpRecord>(
    journalId ? `entity:JournalEntry:record:${journalId}` : null,
    (signal) => getEntity('JournalEntry', journalId, signal),
  );
  const status = journalId ? text(journal.data, 'status') : 'draft';
  const editable = canWrite && status === 'draft' && (!journalId || journal.data !== undefined);
  const ledger = useErpResource<EntityPage>(
    journalId && journal.data && status !== 'draft' && status !== 'cancelled'
      ? `entity:TransactionLedger:journal:${journalId}`
      : null,
    (signal) =>
      listEntities('TransactionLedger', {
        filter: { journal_id: journalId },
        sort: 'created_at',
        size: 200,
        fields: LEDGER_FIELDS,
        signal,
      }),
  );

  const [header, setHeader] = useState(() => headerOf(undefined, today));
  const [lines, setLines] = useState<JournalLineDraft[]>(() => [emptyLine(), emptyLine()]);
  const [baseline, setBaseline] = useState(() => journalSignature(headerOf(undefined, today), []));
  const [loadedFor, setLoadedFor] = useState('');
  const [touched, setTouched] = useState(false);
  const [confirmCancel, setConfirmCancel] = useState(false);
  const [activePresetId, setActivePresetId] = useState<string | null>(null);
  const schedule = useJournalSchedule(
    journalId,
    journal.data,
    editable ? header.journal_date : text(journal.data, 'journal_date').slice(0, 10),
  );

  const activePreset = JOURNAL_STARTER_PRESETS.find((p) => p.id === activePresetId);

  const selectPreset = (preset: JournalStarterPreset | null) => {
    if (activePreset?.spread) schedule.reset();
    if (!preset) {
      setActivePresetId(null);
      setHeader(headerOf(undefined, header.journal_date || today));
      setLines([emptyLine(), emptyLine()]);
      return;
    }
    const next = applyJournalPreset(preset, header, accounts.data?.items ?? []);
    setActivePresetId(preset.id);
    setHeader(next.header);
    setLines(next.lines);
  };

  const spread = (total: string, months: string): string | null => {
    const plan = spreadPlan(
      parseAmount(total) ?? 0,
      Number(months.trim() || Number.NaN),
      header.journal_date,
      decimals,
    );
    if (!plan) return 'Enter what was paid and a number of months from 2 to 600.';
    const part = plan.part.toFixed(decimals);
    setLines((current) =>
      current.map((line, i) =>
        i === 0 ? { ...line, debit: part } : i === 1 ? { ...line, credit: part } : line,
      ),
    );
    schedule.change({
      ...plan.schedule,
      reverseOn: schedule.schedule.reverseOn,
      autoPost: schedule.schedule.autoPost,
    });
    return null;
  };

  // What the server holds as far as the editor knows: the journal last loaded or saved.
  const savedContent = useRef('');

  // A loaded journal fills the editor once; a reload after saving refreshes it. The reload
  // that brings back the page's own save leaves what was typed while it was on its way.
  useEffect(() => {
    if (!journalId) {
      if (loadedFor) {
        setHeader(headerOf(undefined, today));
        setLines([emptyLine(), emptyLine()]);
        setBaseline(journalSignature(headerOf(undefined, today), []));
        setLoadedFor('');
        savedContent.current = '';
      }
      return;
    }
    const record = journal.data;
    if (!record || record.id !== journalId) return;
    const stamp = `${journalId}:${text(record, 'updated_at')}`;
    if (stamp === loadedFor) return;
    const recordHeader = headerOf(record, today);
    const stored = linesFromEntries(record['entries']);
    const landed = journalContent(recordHeader, stored, decimals);
    setLoadedFor(stamp);
    const typedSince = journalSignature(header, lines) !== baseline;
    if (typedSince && landed === savedContent.current) return;
    savedContent.current = landed;
    setHeader(recordHeader);
    setLines([...stored, emptyLine(), emptyLine()].slice(0, Math.max(2, stored.length)));
    setBaseline(journalSignature(recordHeader, stored));
    setTouched(false);
  }, [journalId, journal.data, loadedFor, today, header, lines, baseline, decimals]);

  const refs = useMemo(() => accountRefs(accounts.data?.items ?? []), [accounts.data]);
  const accountById = useMemo(() => new Map(refs.list.map((a) => [a.id, a])), [refs]);
  const grouped = useMemo(() => groupAccountRefs(refs.list, refs.inactive), [refs]);

  const totals = useMemo(() => journalTotals(lines, decimals), [lines, decimals]);
  const problemsByLine = useMemo(
    () => new Map(lineProblems(lines, decimals).map((p) => [p.key, p.message])),
    [lines, decimals],
  );

  const setLine = (key: string, patch: Partial<JournalLineDraft>) => {
    setTouched(true);
    setLines((current) => current.map((l) => (l.key === key ? { ...l, ...patch } : l)));
  };

  const actions = useJournalActions({
    journalId,
    updatedAt: text(journal.data, 'updated_at'),
    header,
    lines,
    accounts: accountById,
    decimals,
    schedule,
    onSaved: () => {
      setTouched(false);
      setBaseline(journalSignature(header, lines));
      savedContent.current = journalContent(header, lines, decimals);
    },
    onCreated: (id) => setJournalId(id),
    onCancelled: journal.reload,
  });
  const { busy, error, postBlockers } = actions;
  const dirty = schedule.dirty || (editable && journalSignature(header, lines) !== baseline);
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'This journal has edits that are not saved as a draft.',
  });
  const leaveTo = (to: string) => (event: MouseEvent<HTMLAnchorElement>) => {
    if (!dirty) return;
    event.preventDefault();
    guard(() => void navigate(to));
  };
  const runAction = (kind: 'save' | 'post') => {
    setTouched(true);
    void actions.run(kind);
  };

  useEffect(() => {
    if (error) focusFirstInvalid(editorRef.current);
  }, [error]);

  const statusOption = STATUS_OPTIONS.find((o) => o.value === status);
  const source = sourceDocumentLink(
    journal.data?.['reference_type'],
    journal.data?.['reference_id'],
  );
  const number = text(journal.data, 'journal_number');
  const title = journalId ? (number ? `Journal ${number}` : 'Journal') : 'New journal';

  const viewRows = useMemo(
    () =>
      !journalId || editable
        ? []
        : journalViewRows(ledger.data?.items ?? [], journal.data?.['entries']),
    [journalId, editable, ledger.data, journal.data],
  );

  const accountLabel = (id: string) => {
    const a = accountById.get(id);
    return a ? `${a.code} ${a.name}`.trim() : id ? 'Unknown account' : '—';
  };

  return (
    <ErpPage
      icon={NotebookPenIcon}
      eyebrow="Finance"
      title={title}
      description={
        editable
          ? 'Debit and credit lines on any accounts. Save it as a draft, or post it once debits equal credits.'
          : 'A journal’s lines as posted to the ledger, and the document that posted it.'
      }
      actions={
        <>
          {journalId && canWrite && (
            <ButtonLink
              size="sm"
              variant="quiet"
              to={financePath('journal-entry')}
              onClick={leaveTo(financePath('journal-entry'))}
              icon={<FilePlus2Icon className="size-3.5" />}
            >
              New journal
            </ButtonLink>
          )}
          <ButtonLink
            size="sm"
            variant="quiet"
            to={financePath('journals')}
            onClick={leaveTo(financePath('journals'))}
            icon={<BookOpenTextIcon className="size-3.5" />}
          >
            All journals
          </ButtonLink>
          {journalId && (
            <RefreshButton
              loading={journal.loading || ledger.loading}
              onClick={() => {
                journal.reload();
                if (!editable) ledger.reload();
              }}
            />
          )}
        </>
      }
    >
      {journalId && journal.error && !journal.data ? (
        <RecordLoadFailed
          noun="journal entry"
          title="Could not load the journal"
          record={journal}
          back={{ to: financePath('journals'), label: 'All journals' }}
        />
      ) : (
        <ErpStack>
          <RecordAutomationBar
            entity="JournalEntry"
            recordId={journalId || undefined}
            recordLabel={journalId ? title : undefined}
            record={journal.data}
          />
          {journalId && journal.data && (
            <JournalMeta
              journalId={journalId}
              status={status}
              statusOption={statusOption}
              typeLabel={TYPE_LABELS.get(text(journal.data, 'journal_type')) ?? 'General'}
              date={text(journal.data, 'journal_date').slice(0, 10)}
              autoGenerated={journal.data['is_auto_generated'] === true}
              source={source}
              description={editable ? undefined : text(journal.data, 'description')}
              reference={editable ? undefined : text(journal.data, 'reference_number')}
            />
          )}

          {editable ? (
            <ErpStack ref={editorRef}>
              {!journalId && (
                <div
                  role="region"
                  aria-label="Journal templates"
                  className="rounded-[var(--radius)] border border-edge bg-panel2/60 p-2.5"
                >
                  <div className="mb-1.5 flex items-center justify-between gap-2">
                    <span
                      className={cn(
                        chromeText.xs,
                        'inline-flex items-center gap-1.5 font-medium text-ink2',
                      )}
                    >
                      <SparklesIcon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
                      <span>Start from template</span>
                    </span>
                    {activePresetId && (
                      <button
                        tabIndex={0}
                        type="button"
                        onClick={() => selectPreset(null)}
                        className={cn(
                          chromeText.xs,
                          focusRing,
                          'rounded px-1.5 py-0.5 text-ink3 hover:text-ink',
                        )}
                      >
                        Reset
                      </button>
                    )}
                  </div>
                  <div className="flex flex-wrap gap-1.5">
                    {JOURNAL_STARTER_PRESETS.map((preset) => {
                      const selected = preset.id === activePresetId;
                      return (
                        <button
                          tabIndex={0}
                          key={preset.id}
                          type="button"
                          aria-pressed={selected}
                          title={preset.description}
                          onClick={() => selectPreset(selected ? null : preset)}
                          className={cn(
                            chromeText.xs,
                            RADIUS_CTRL,
                            focusRing,
                            'border px-2.5 py-1 font-medium transition-colors',
                            selected
                              ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                              : 'border-edge bg-panel text-ink2 hover:border-edge2 hover:text-ink',
                          )}
                        >
                          {preset.label}
                        </button>
                      );
                    })}
                  </div>
                  {activePreset?.spread && <SpreadFields onSpread={spread} />}
                </div>
              )}
              <ErpSection title="Journal" padded landmark>
                <JournalHeaderFields
                  header={header}
                  dateError={
                    touched && !/^\d{4}-\d{2}-\d{2}$/.test(header.journal_date)
                      ? 'Pick the journal date.'
                      : undefined
                  }
                  types={MANUAL_TYPES}
                  typeLabel={(type) => TYPE_LABELS.get(type) ?? type}
                  onChange={(patch) => {
                    setTouched(true);
                    setHeader((h) => ({ ...h, ...patch }));
                  }}
                />
              </ErpSection>

              <JournalLinesEditor
                lines={lines}
                accountGroups={grouped}
                inactive={refs.inactive}
                accountLabel={accountLabel}
                costCenters={costCenters.centers}
                problems={touched ? problemsByLine : emptyProblems}
                totals={totals}
                decimals={decimals}
                money={money}
                describedBy={error ? errorId : undefined}
                onChange={setLine}
                onRemove={(key) => {
                  setTouched(true);
                  setLines((current) => current.filter((l) => l.key !== key));
                }}
                onAdd={() => setLines((current) => [...current, emptyLine()])}
              />

              <ErpSection title="Repeat and reverse" padded>
                <JournalScheduleFields
                  schedule={schedule.schedule}
                  problems={schedule.problems}
                  journalDate={header.journal_date}
                  today={today}
                  canRepeat={can('journalentry:edit') && !text(journal.data, 'recurring_source_id')}
                  canPost={canWrite}
                  onChange={schedule.change}
                />
                {schedule.schedule.lastAmount > 0 && (
                  <p className={cn(chromeText.sm, 'm-0 mt-2 text-ink3')}>
                    {totals.debit === schedule.schedule.partAmount
                      ? `The last copy is for ${money(schedule.schedule.lastAmount)}, so the parts add up to the whole.`
                      : 'The amounts were changed, so every copy is for the same amount as this journal.'}
                  </p>
                )}
              </ErpSection>

              {error && <Notice id={errorId}>{error}</Notice>}
              <ErpToolbar
                label="Journal actions"
                sticky="bottom"
                end={
                  <>
                    {journalId && (
                      <Btn
                        variant="danger"
                        onClick={() => setConfirmCancel(true)}
                        disabled={busy !== null}
                      >
                        Cancel draft
                      </Btn>
                    )}
                    <Btn
                      variant="ghost"
                      onClick={() => runAction('save')}
                      disabled={busy !== null && busy !== 'save'}
                      loading={busy === 'save'}
                    >
                      {busy === 'save' ? 'Saving…' : 'Save draft'}
                    </Btn>
                    <Btn
                      variant="primary"
                      icon={<SendIcon className="size-3.5" />}
                      onClick={() => runAction('post')}
                      disabled={(busy !== null && busy !== 'post') || postBlockers.length > 0}
                      loading={busy === 'post'}
                      title={postBlockers[0]}
                    >
                      {busy === 'post' ? 'Posting…' : 'Post journal'}
                    </Btn>
                  </>
                }
              />
            </ErpStack>
          ) : journalId && journal.data ? (
            <>
              <JournalLinesView
                rows={viewRows}
                journalDate={text(journal.data, 'journal_date')}
                postedAt={status === 'posted' ? text(journal.data, 'posted_at') : undefined}
                loading={ledger.loading}
                accountLabel={accountLabel}
                costCenterLabel={costCenters.labelOf}
                money={money}
              />
              <JournalScheduleSection
                key={journalId}
                journalId={journalId}
                record={journal.data}
                state={schedule}
                today={today}
                money={money}
                canRepeat={can('journalentry:edit')}
                canPost={canWrite}
              />
              <AttachmentsPanel
                entity="JournalEntry"
                recordId={journalId}
                title="Supporting documents"
                emptyText="No receipts or supporting documents are attached to this journal yet."
                always
              />
            </>
          ) : journalId ? (
            <ErpSection title="Lines" collapsible={false}>
              <PanelSkeleton label="Loading the journal" lines={4} />
            </ErpSection>
          ) : (
            <ErpEmpty
              className="py-3"
              icon={<NotebookPenIcon />}
              title="You can read journals but not write them"
              hint="Ask a finance administrator for journal access."
              action={
                <ButtonLink size="sm" variant="quiet" to={financePath('journals')}>
                  All journals
                </ButtonLink>
              }
            />
          )}
        </ErpStack>
      )}

      <ConfirmDialog
        open={confirmCancel}
        title={`Cancel ${number ? `journal ${number}` : 'this draft'}?`}
        body="A cancelled draft stays in Journals but can no longer be edited or posted."
        confirmLabel="Cancel draft"
        cancelLabel="Keep draft"
        busy={busy === 'cancel'}
        onConfirm={() => void actions.cancelDraft().then(() => setConfirmCancel(false))}
        onClose={() => setConfirmCancel(false)}
      />
      {prompt}
    </ErpPage>
  );
}
