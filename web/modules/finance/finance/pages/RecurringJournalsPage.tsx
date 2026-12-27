import { useState } from 'react';
import { Link } from 'react-router-dom';
import { NotebookPenIcon, RepeatIcon, SendIcon, Undo2Icon } from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyStatePresentational,
  focusRing,
  useToast,
} from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { journalPostHeld } from '../lib/approvalHold';
import { FREQUENCIES, type JournalSchedules, type ScheduledJournal } from '../lib/journalSchedule';
import { LEDGER_CACHES } from '../lib/ledgerCaches';
import { financePath, journalPath } from '../lib/links';
import { Notice } from '../components/Notice';
import { PanelSkeleton } from '../components/ReportParts';

const LINK = cn(focusRing, 'rounded text-[var(--eh-ink,var(--accent))] hover:underline');
const dayOf = (iso: string | undefined) => (iso ? dayMediumLabel(iso) : '');
const nameOf = (j: ScheduledJournal) => j.description || j.journal_number || 'Untitled journal';
const messageOf = (err: unknown, fallback: string) =>
  err instanceof Error && err.message ? err.message : fallback;

function JournalName({ journal }: { readonly journal: ScheduledJournal }) {
  return (
    <span className="flex flex-col">
      <Link className={LINK} to={journalPath(journal.journal_id)}>
        {nameOf(journal)}
      </Link>
      {journal.problem && <span className={cn(chromeText.xs, 'text-bad')}>{journal.problem}</span>}
    </span>
  );
}

/**
 * Finance → Repeating journals: everything journals do by themselves. The
 * copies waiting to be posted come first, then the journals that repeat and
 * when, then the ones that will reverse.
 */
export default function RecurringJournalsPage() {
  const can = useErpCan();
  const canPost = can('journalentry:create');
  const canEdit = can('journalentry:edit');
  const currency = useErpCurrency();
  const money = (value: number) => formatMoney(value, currency);
  const toast = useToast();
  const schedules = useErpResource<JournalSchedules>('fn:getJournalSchedules:', (signal) =>
    callErpFunction<JournalSchedules>('getJournalSchedules', {}, signal),
  );
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [stopping, setStopping] = useState<ScheduledJournal | null>(null);
  const { data } = schedules;
  const firstVisit =
    data !== undefined &&
    data.repeating.length === 0 &&
    data.reversals.length === 0 &&
    data.unposted.length === 0;

  const act = async (journal: ScheduledJournal, run: () => Promise<string>, failed: string) => {
    setBusy(journal.journal_id);
    setError(null);
    try {
      toast.push(await run(), 'success');
      for (const prefix of LEDGER_CACHES) invalidateErpResources(prefix);
      schedules.reload();
    } catch (err) {
      setError(`${nameOf(journal)}: ${messageOf(err, failed)}`);
    } finally {
      setBusy(null);
    }
  };
  const post = (journal: ScheduledJournal) =>
    act(
      journal,
      async () => {
        const result = await callErpFunction<Record<string, unknown>>('postJournal', {
          journal_id: journal.journal_id,
        });
        return journalPostHeld(result) ? 'Journal sent for approval' : 'Journal posted';
      },
      'the journal was not posted.',
    );
  const stop = (journal: ScheduledJournal) =>
    act(
      journal,
      async () => {
        await callErpFunction('stopJournalRecurrence', { journal_id: journal.journal_id });
        return 'Journal no longer repeats';
      },
      'the journal still repeats.',
    ).then(() => setStopping(null));

  const nameColumn: DataTableColumn<ScheduledJournal> = {
    key: 'name',
    header: 'Journal',
    render: (j) => <JournalName journal={j} />,
  };
  const amountColumn: DataTableColumn<ScheduledJournal> = {
    key: 'amount',
    header: 'Amount',
    align: 'right',
    render: (j) => money(j.amount),
  };
  const unpostedColumns: DataTableColumn<ScheduledJournal>[] = [
    nameColumn,
    { key: 'date', header: 'Date', render: (j) => dayOf(j.journal_date) },
    amountColumn,
    {
      key: 'post',
      header: '',
      align: 'right',
      render: (j) =>
        j.status === 'pending' ? (
          <Chip tone="warn" icon={null}>
            Waiting for approval
          </Chip>
        ) : canPost ? (
          <Btn
            size="sm"
            variant="ghost"
            icon={<SendIcon className="size-3.5" />}
            aria-label={`Post ${nameOf(j)} of ${dayOf(j.journal_date)}`}
            loading={busy === j.journal_id}
            disabled={busy !== null}
            onClick={() => void post(j)}
          >
            Post
          </Btn>
        ) : null,
    },
  ];
  const repeatingColumns: DataTableColumn<ScheduledJournal>[] = [
    nameColumn,
    {
      key: 'repeats',
      header: 'Repeats',
      render: (j) => FREQUENCIES.find((f) => f.value === j.frequency)?.label ?? '',
    },
    {
      key: 'next',
      header: 'Next copy',
      render: (j) =>
        j.finished ? (
          <Chip tone="muted" icon={null}>
            Finished
          </Chip>
        ) : (
          dayOf(j.next_date)
        ),
    },
    { key: 'until', header: 'Until', render: (j) => dayOf(j.end_date) || 'You stop it' },
    {
      key: 'posting',
      header: 'Copies',
      render: (j) => (j.auto_post ? 'Posted by themselves' : 'Wait as drafts'),
    },
    amountColumn,
    {
      key: 'stop',
      header: '',
      align: 'right',
      render: (j) =>
        canEdit ? (
          <Btn
            size="sm"
            variant="quiet"
            aria-label={`Stop repeating ${nameOf(j)}`}
            disabled={busy !== null}
            onClick={() => setStopping(j)}
          >
            Stop
          </Btn>
        ) : null,
    },
  ];
  const reversalColumns: DataTableColumn<ScheduledJournal>[] = [
    nameColumn,
    { key: 'date', header: 'Date', render: (j) => dayOf(j.journal_date) },
    { key: 'reverse', header: 'Reverses on', render: (j) => dayOf(j.reverse_on) },
    amountColumn,
  ];

  return (
    <ErpPage
      icon={RepeatIcon}
      eyebrow="Finance"
      title="Repeating journals"
      description="Journals that are written again each period, and accruals that reverse on a day set ahead. Copies are written once a day."
      actions={
        <>
          {canPost && (
            <ButtonLink
              size="sm"
              variant="quiet"
              to={financePath('journal-entry')}
              icon={<NotebookPenIcon className="size-3.5" />}
            >
              New journal
            </ButtonLink>
          )}
          <RefreshButton
            loading={schedules.loading}
            onClick={schedules.reload}
            updatedAt={schedules.updatedAt}
          />
        </>
      }
    >
      {schedules.error && !data ? (
        <LoadFailed
          title="Could not load the repeating journals"
          error={schedules.error}
          onRetry={schedules.reload}
        />
      ) : !data ? (
        <PanelSkeleton label="Loading the repeating journals" lines={6} />
      ) : firstVisit ? (
        <EmptyStatePresentational
          icon={RepeatIcon}
          title={canPost ? 'Set up a repeating journal' : 'No journal repeats yet'}
          description={
            canPost
              ? 'Write a journal, such as rent or loan interest, then choose how often it repeats or the day it should reverse.'
              : 'Journals that repeat or reverse on a set day show here.'
          }
        >
          {canPost && (
            <ButtonLink
              variant="primary"
              to={financePath('journal-entry')}
              icon={<NotebookPenIcon className="size-3.5" />}
            >
              New journal
            </ButtonLink>
          )}
        </EmptyStatePresentational>
      ) : (
        <ErpStack>
          {schedules.data && schedules.lastError && (
            <RefreshFailed
              quiet
              what="the repeating journals"
              error={schedules.lastError}
              onRetry={schedules.reload}
            />
          )}
          {error && <Notice>{error}</Notice>}
          {data.truncated && (
            <Notice>Only the first 500 of each list are shown. The rest are in Journals.</Notice>
          )}
          {data.unposted.length > 0 && (
            <ErpSection title="Copies to post" count={data.unposted.length}>
              <DataTable
                label="Copies waiting to be posted"
                columns={unpostedColumns}
                rows={data.unposted}
                rowKey={(j) => j.journal_id}
                empty={{ title: 'Nothing is waiting' }}
              />
            </ErpSection>
          )}
          <ErpSection title="Repeating" count={data.repeating.length}>
            <DataTable
              label="Journals that repeat"
              columns={repeatingColumns}
              rows={data.repeating}
              rowKey={(j) => j.journal_id}
              empty={{
                title: 'No journal repeats yet',
                hint: 'Write a journal, or open one, and choose how often it repeats: rent, loan interest, a prepaid cost spread over months.',
              }}
            />
          </ErpSection>
          <ErpSection title="Set to reverse" count={data.reversals.length}>
            <DataTable
              label="Journals set to reverse"
              columns={reversalColumns}
              rows={data.reversals}
              rowKey={(j) => j.journal_id}
              empty={{
                title: 'No journal is set to reverse',
                hint: 'Give a month-end accrual the day it should reverse, usually the first of the next month.',
                icon: <Undo2Icon />,
              }}
            />
          </ErpSection>
        </ErpStack>
      )}
      <ConfirmDialog
        open={stopping !== null}
        title={`Stop repeating ${stopping ? nameOf(stopping) : ''}?`}
        body="No more copies are written. The copies there are stay as they are."
        confirmLabel="Stop repeating"
        cancelLabel="Keep it"
        busy={busy !== null}
        onConfirm={() => stopping && void stop(stopping)}
        onClose={() => setStopping(null)}
      />
    </ErpPage>
  );
}
