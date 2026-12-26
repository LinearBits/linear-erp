import { useMemo, useState } from 'react';
import { DoorOpenIcon, SaveIcon, SendIcon, Trash2Icon, Undo2Icon } from 'lucide-react';
import { Btn, Chip, Field, TextInput } from '@linearbits/sdk/ui';
import { dayMediumLabel, localIsoDay } from '@erp/kit/days';
import { countOf, formatDate, formatMoney } from '@erp/kit/format';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpEmpty, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { currencyDecimals } from '../lib/bankStatement';
import { accountRefs } from '../lib/journalDraft';
import {
  parseOpenDocuments,
  parseTrialBalance,
  type DocumentDraft,
  type LineDraft,
  type OpeningSide,
} from '../lib/openingBalances';
import { Notice } from '../components/Notice';
import { OpeningCheckSection } from '../components/OpeningCheck';
import { OpeningDocumentsSection } from '../components/OpeningDocumentsSection';
import { OpeningLinesSection } from '../components/OpeningLinesSection';
import { OpeningPosted, ReverseOpeningSheet } from '../components/OpeningPosted';
import { PanelSkeleton } from '../components/ReportParts';
import { useAccounts } from '../components/useAccounts';
import { useOpeningBalances } from '../components/useOpeningBalances';

/** Rows read from a file, waiting for the word to replace the ones there. */
interface Replacement {
  readonly what: string;
  readonly current: number;
  readonly apply: () => void;
}

/**
 * Finance → Opening balances: what a business brings in from its old books on
 * the day it switches. The trial balance and the unpaid invoices and bills
 * behind it are typed or read from CSVs into a draft, checked by the server,
 * then posted as one, and can be taken back as one.
 */
export default function OpeningBalancesPage() {
  const can = useErpCan();
  const canWrite = can('journalentry:create');
  const canReverse = can('journalentry:edit');
  const base = useErpCurrency();
  const opening = useOpeningBalances();
  const { set, draft, busy, dirty, rowProblems, general } = opening;
  const currency = set?.currency || base || '';
  const decimals = currencyDecimals(currency);
  const money = (value: number) => formatMoney(value, currency);
  const accounts = useAccounts(can('account:view'));
  const refs = useMemo(() => accountRefs(accounts.data?.items ?? []), [accounts.data]);
  const [confirm, setConfirm] = useState<'post' | 'discard' | 'reverse' | null>(null);
  const [replacement, setReplacement] = useState<Replacement | null>(null);
  const [fileNote, setFileNote] = useState<string | null>(null);
  const { prompt } = useUnsavedChanges(dirty, {
    body: 'The opening balances have edits that are not saved in the draft.',
  });

  const posted = set?.status === 'posted';
  const check = set?.check;
  const difference = check?.difference ?? 0;
  const documentsOf = (side: OpeningSide) => draft?.documents.filter((d) => d.side === side) ?? [];

  const readFile = <T,>(
    fileName: string,
    what: string,
    current: number,
    parse: () => { readonly rows: readonly T[]; readonly skipped: number },
    apply: (rows: readonly T[]) => void,
  ) => {
    opening.setError(null);
    setFileNote(null);
    let parsed;
    try {
      parsed = parse();
    } catch (err) {
      opening.setError(
        `${fileName}: ${err instanceof Error ? err.message : 'The file could not be read.'}`,
      );
      return;
    }
    const { rows, skipped } = parsed;
    const land = () => {
      apply(rows);
      setReplacement(null);
      setFileNote(
        `Read ${countOf(rows.length, 'row')} from ${fileName}${skipped > 0 ? `; left out ${countOf(skipped, 'row')} with no balance or a total` : ''}. Save the draft to check ${rows.length === 1 ? 'it' : 'them'}.`,
      );
    };
    if (current === 0) land();
    else setReplacement({ what, current, apply: land });
  };

  const setDocuments = (side: OpeningSide, rows: readonly DocumentDraft[], edited?: string) => {
    const other = draft?.documents.filter((d) => d.side !== side) ?? [];
    opening.edit(
      { documents: side === 'receivable' ? [...rows, ...other] : [...other, ...rows] },
      edited,
    );
  };

  const documentsSection = (side: OpeningSide) => (
    <OpeningDocumentsSection
      side={side}
      documents={documentsOf(side)}
      problems={rowProblems}
      base={currency}
      decimals={decimals}
      cutoverDate={draft?.cutoverDate ?? ''}
      money={money}
      busy={busy !== null}
      onChange={(rows, edited) => setDocuments(side, rows, edited)}
      onCsv={(text, fileName) =>
        readFile(
          fileName,
          side === 'receivable' ? 'customer invoices' : 'supplier bills',
          documentsOf(side).length,
          () => parseOpenDocuments(text, side, (code) => currencyDecimals(code || currency)),
          (rows) => setDocuments(side, rows),
        )
      }
    />
  );

  const failed = !set && opening.resource.error ? opening.resource.error : null;
  return (
    <ErpPage
      size="small"
      icon={DoorOpenIcon}
      eyebrow="Finance"
      title="Opening balances"
      description="What your business had, owed and was owed on the day you switch. Bring it in once, and your reports carry on from your old books."
      actions={
        <>
          {set && !posted && canWrite && (
            <>
              {set.status === 'draft' && (
                <Btn
                  variant="quiet"
                  icon={<Trash2Icon className="size-3.5" />}
                  disabled={busy !== null}
                  onClick={() => setConfirm('discard')}
                >
                  Discard draft
                </Btn>
              )}
              <Btn
                variant={dirty || set.status === 'none' ? 'primary' : 'ghost'}
                icon={<SaveIcon className="size-3.5" />}
                loading={busy === 'save'}
                disabled={busy !== null || (!dirty && set.status === 'draft')}
                onClick={() => {
                  setFileNote(null);
                  void opening.save();
                }}
              >
                {busy === 'save' ? 'Checking…' : 'Save and check'}
              </Btn>
              <Btn
                variant={dirty || set.status === 'none' ? 'ghost' : 'primary'}
                icon={<SendIcon className="size-3.5" />}
                loading={busy === 'post'}
                disabled={busy !== null || dirty || !check?.ready}
                title={
                  dirty
                    ? 'Save and check the draft first.'
                    : check && !check.ready
                      ? 'Correct what the check found first.'
                      : undefined
                }
                onClick={() => setConfirm('post')}
              >
                Post
              </Btn>
            </>
          )}
          {posted && canReverse && (
            <Btn
              variant="ghost"
              icon={<Undo2Icon className="size-3.5" />}
              disabled={busy !== null}
              onClick={() => {
                opening.setError(null);
                setConfirm('reverse');
              }}
            >
              Take back
            </Btn>
          )}
          <RefreshButton
            updatedAt={opening.resource.updatedAt}
            loading={opening.resource.loading}
            onClick={() => {
              opening.resource.reload();
              accounts.reload();
            }}
          />
        </>
      }
    >
      {failed ? (
        <LoadFailed
          title="Could not load the opening balances"
          error={failed}
          onRetry={opening.resource.reload}
        />
      ) : !set || !draft ? (
        <PanelSkeleton label="Loading the opening balances" lines={6} />
      ) : (
        <ErpStack>
          {opening.error && confirm !== 'reverse' && <Notice>{opening.error}</Notice>}
          {fileNote && <Notice tone="warn">{fileNote}</Notice>}
          {posted ? (
            <OpeningPosted set={set} money={money} />
          ) : !canWrite && set.status === 'none' ? (
            <ErpEmpty
              icon={<DoorOpenIcon />}
              title="No opening balances yet"
              hint="Someone who may create journal entries brings them in here."
            />
          ) : (
            <fieldset
              disabled={!canWrite || busy !== null}
              className="m-0 flex min-w-0 flex-col gap-[var(--erp-gap,0.75rem)] border-0 p-0"
            >
              <legend className="sr-only">Opening balances draft</legend>
              {set.reversed && (
                <Notice tone="warn">
                  The opening balances of {dayMediumLabel(set.reversed.cutover_date.slice(0, 10))}{' '}
                  were taken back {formatDate(set.reversed.reversed_at)}: {set.reversed.reason}
                </Notice>
              )}
              <ErpSection
                title="The day you switch"
                actions={
                  <Chip tone="muted">{set.status === 'draft' ? 'Draft' : 'Not started'}</Chip>
                }
              >
                <div className="max-w-md px-3 py-2">
                  <Field
                    label="Cutover date"
                    required
                    hint="The last day of your old books. Everything after it is entered here as usual."
                    error={general.find((p) => p.section === 'date')?.message}
                  >
                    <TextInput
                      type="date"
                      required
                      max={localIsoDay()}
                      value={draft.cutoverDate}
                      onChange={(e) => opening.edit({ cutoverDate: e.target.value })}
                    />
                  </Field>
                </div>
              </ErpSection>
              {accounts.error && !accounts.data && (
                <LoadFailed
                  title="Could not load the accounts"
                  error={accounts.error}
                  onRetry={accounts.reload}
                />
              )}
              <OpeningLinesSection
                lines={draft.lines}
                accounts={refs.list}
                inactive={refs.inactive}
                problems={rowProblems}
                decimals={decimals}
                money={money}
                busy={busy !== null || !accounts.data}
                onChange={(lines, edited) => opening.edit({ lines }, edited)}
                onCsv={(text, fileName) =>
                  readFile<LineDraft>(
                    fileName,
                    'trial balance lines',
                    draft.lines.length,
                    () =>
                      parseTrialBalance(
                        text,
                        refs.list.filter((a) => !refs.inactive.has(a.id)),
                        decimals,
                      ),
                    (lines) => opening.edit({ lines }),
                  )
                }
              />
              {documentsSection('receivable')}
              {documentsSection('payable')}
              {check && (
                <OpeningCheckSection
                  check={check}
                  general={general}
                  rowProblems={rowProblems.size}
                  stale={dirty}
                  money={money}
                />
              )}
            </fieldset>
          )}
        </ErpStack>
      )}

      <ConfirmDialog
        open={confirm === 'post'}
        title="Post the opening balances?"
        body={`They go into the books dated ${dayMediumLabel((set?.cutover_date ?? '').slice(0, 10))}, and the unpaid documents become invoices and bills you can collect and pay.${
          difference !== 0
            ? ` The debits and credits differ by ${money(Math.abs(difference))}, which stays on opening balance equity.`
            : ''
        } You can take them back until one of the documents is paid.`}
        confirmLabel={difference !== 0 ? 'Post with the difference' : 'Post'}
        tone="primary"
        busy={busy === 'post'}
        onConfirm={() => void opening.post().then(() => setConfirm(null))}
        onClose={() => setConfirm(null)}
      />
      <ConfirmDialog
        open={confirm === 'discard'}
        title="Discard this draft?"
        body="The balances and documents entered here are given up. Nothing has been posted."
        confirmLabel="Discard draft"
        cancelLabel="Keep draft"
        busy={busy === 'discard'}
        onConfirm={() => void opening.discard().then(() => setConfirm(null))}
        onClose={() => setConfirm(null)}
      />
      <ConfirmDialog
        open={replacement !== null}
        title={`Replace the ${replacement?.what ?? 'rows'}?`}
        body={`The file's rows take the place of the ${countOf(replacement?.current ?? 0, 'row')} already there.`}
        confirmLabel="Replace"
        onConfirm={() => replacement?.apply()}
        onClose={() => setReplacement(null)}
      />
      {confirm === 'reverse' && set && (
        <ReverseOpeningSheet
          set={set}
          busy={busy === 'reverse'}
          error={opening.error}
          onReverse={(reason) =>
            void opening.reverse(reason).then((next) => {
              if (next) setConfirm(null);
            })
          }
          onClose={() => {
            opening.setError(null);
            setConfirm(null);
          }}
        />
      )}
      {prompt}
    </ErpPage>
  );
}
