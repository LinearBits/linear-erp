import { useEffect, useId, useMemo, useRef, useState, type MouseEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { BookOpenText, FilePlus2, NotebookPen, Send } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { localIsoDay } from '@erp/kit/days';
import type { ErpFieldOption, ErpRecord } from '@erp/kit/entity';
import { formatMoney } from '@erp/kit/format';
import { getEntity, listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpEmpty, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { JOURNAL_TYPES, journalsSurface } from '../ledgerSurfaces';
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
  type JournalLineDraft,
} from '../lib/journalDraft';
import { financePath } from '../lib/links';
import { sourceDocumentLink } from '../lib/sourceDocs';
import { JournalLinesEditor, JournalLinesView } from '../ui/JournalLines';
import { JournalHeaderFields, JournalMeta, type JournalHeader } from '../ui/JournalParts';
import { Notice } from '../ui/Notice';
import { PanelSkeleton } from '../ui/ReportParts';
import { useAccounts } from '../ui/useAccounts';
import { useJournalActions } from '../ui/useJournalActions';

const STATUS_OPTIONS: readonly ErpFieldOption[] =
  journalsSurface.fields.find((f) => f.key === 'status')?.options ?? [];
const TYPE_LABELS = new Map(JOURNAL_TYPES.map((o) => [o.value, o.label]));
const MANUAL_TYPES = [
  { value: 'general', label: 'General' },
  { value: 'adjustment', label: 'Adjustment' },
] as const;
const NO_PROBLEMS: ReadonlyMap<string, string> = new Map();
const LEDGER_FIELDS = ['account_id', 'debit', 'credit', 'notes', 'description', 'transaction_date'];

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

  const accounts = useAccounts();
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
    onSaved: () => {
      setTouched(false);
      setBaseline(journalSignature(header, lines));
      savedContent.current = journalContent(header, lines, decimals);
    },
    onCreated: (id) => setJournalId(id),
    onCancelled: journal.reload,
  });
  const { busy, error, postBlockers } = actions;
  const dirty = editable && journalSignature(header, lines) !== baseline;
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
      icon={NotebookPen}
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
              icon={<FilePlus2 className="size-3.5" />}
            >
              New journal
            </ButtonLink>
          )}
          <ButtonLink
            size="sm"
            variant="quiet"
            to={financePath('journals')}
            onClick={leaveTo(financePath('journals'))}
            icon={<BookOpenText className="size-3.5" />}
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
        <LoadFailed
          title="Could not load the journal"
          error={journal.error}
          onRetry={journal.reload}
        />
      ) : (
        <ErpStack>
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
                problems={touched ? problemsByLine : NO_PROBLEMS}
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
                      icon={<Send className="size-3.5" />}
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
            <JournalLinesView
              rows={viewRows}
              journalDate={text(journal.data, 'journal_date')}
              postedAt={status === 'posted' ? text(journal.data, 'posted_at') : undefined}
              loading={ledger.loading}
              accountLabel={accountLabel}
              money={money}
            />
          ) : journalId ? (
            <ErpSection title="Lines" collapsible={false}>
              <PanelSkeleton label="Loading the journal" lines={4} />
            </ErpSection>
          ) : (
            <ErpEmpty
              className="py-3"
              icon={<NotebookPen />}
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
