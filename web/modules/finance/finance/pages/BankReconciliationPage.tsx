import { useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  BookCheckIcon,
  BookOpenTextIcon,
  CheckCheckIcon,
  CreditCardIcon,
  FileUpIcon,
  LandmarkIcon,
  StampIcon,
  Trash2Icon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  ConfirmDialog,
  Field,
  focusRing,
  INPUT_CLS,
} from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty, SearchField } from '@erp/components/HubParts';
import { ErpEmpty, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import {
  currencyDecimals,
  isSignedOff,
  ledgerCandidates,
  reconciliationProgress,
  reconciliationSummary,
  type BankReconciliation,
  type BankStatementLine,
} from '../lib/bankStatement';
import { matchesStatementSearch, openLedgerLines, ruleSummary } from '../lib/bankMatch';
import { financePath } from '../lib/links';
import { accountLabel, moneyAccounts } from '../lib/moneyAccounts';
import { companyDay } from '../lib/periods';
import { Notice } from '../components/Notice';
import { PeriodControls } from '../components/PeriodControls';
import {
  ReconciliationKpis,
  ReconciliationProgressBar,
  StatementImportPreview,
} from '../components/ReconciliationParts';
import {
  ledgerLineColumns,
  MatchCell,
  statementLineColumns,
} from '../components/reconciliationColumns';
import { StatementLineSheet } from '../components/StatementLineSheet';
import { useAccounts } from '../components/useAccounts';
import { usePeriodRange } from '../components/usePeriodRange';
import { useReconciliationActions } from '../components/useReconciliationActions';
import { useUrlParams } from '../components/useUrlParams';

type LineFilter = 'all' | 'unmatched' | 'matched' | 'suggested' | 'rules';

function lineFilter(value: string | null): LineFilter {
  return value === 'matched' || value === 'unmatched' || value === 'suggested' || value === 'rules'
    ? value
    : 'all';
}

/**
 * Bank reconciliation for one bank, cash or company card account: import the
 * statement, then match each of its lines to the posted ledger lines it is
 * (`getBankReconciliation`), starting from the server's suggestions.
 */
export default function BankReconciliationPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const today = companyDay(useErpCompany()?.timezone);
  const decimals = currencyDecimals(currency);
  const money = (value: number) => formatMoney(value, currency);
  const [params, setParam] = useUrlParams();
  const period = usePeriodRange('this-month', 'off');
  const range = period.problem ? null : period.range;
  const canWrite = can('journalentry:create');
  const fileRef = useRef<HTMLInputElement>(null);
  const [picks, setPicks] = useState<Readonly<Record<string, string>>>({});
  // The statement line being matched by hand, or a payout no statement shows yet.
  const [sheet, setSheet] = useState<BankStatementLine | 'payout' | null>(null);
  const [removing, setRemoving] = useState<'ask' | 'busy' | null>(null);
  const [posting, setPosting] = useState<'ask' | 'busy' | null>(null);
  const filter = lineFilter(params.get('lines'));
  const [search, setSearch] = useState('');

  const accounts = useAccounts();
  const accountList = useMemo(
    () => moneyAccounts(accounts.data?.items, 'reconcile'),
    [accounts.data],
  );
  const firstAccount = accountList[0]?.id;
  // Without a choice in the URL, the first bank account opens.
  const accountId = params.get('account') || (typeof firstAccount === 'string' ? firstAccount : '');
  const account = accountList.find((a) => a.id === accountId);

  const recon = useErpResource<BankReconciliation>(
    accountId && range ? `fn:getBankReconciliation:${accountId}:${range.from}:${range.to}` : null,
    (signal) =>
      callErpFunction<BankReconciliation>(
        'getBankReconciliation',
        { account_id: accountId, from: range?.from, to: range?.to },
        signal,
      ),
  );
  const data = recon.data;
  const summary = reconciliationSummary(data);
  const progress = reconciliationProgress(data, decimals);
  const openLines = useMemo(() => openLedgerLines(data), [data]);
  const openIds = useMemo(() => new Set(openLines.map((l) => l.ledger_id)), [openLines]);
  const suggestionFor = useMemo(() => {
    const editable = new Set(
      (data?.statement_lines ?? [])
        .filter((line) => !line.ledger_id && !isSignedOff(data, line))
        .map((line) => line.id),
    );
    return new Map(
      (data?.suggestions ?? [])
        .filter((suggestion) => editable.has(suggestion.statement_line_id))
        .map((suggestion) => [suggestion.statement_line_id, suggestion.ledger_id] as const),
    );
  }, [data]);
  const ruleFor = useMemo(
    () => new Map((data?.rule_matches ?? []).map((m) => [m.statement_line_id, m] as const)),
    [data?.rule_matches],
  );
  const { statementLines, suggestions, ruleMatches, unmatchedIds } = useMemo(() => {
    const visible = (data?.statement_lines ?? []).filter((line) => {
      if (!matchesStatementSearch(line, search, decimals)) return false;
      if (filter === 'all') return true;
      if (filter === 'matched') return Boolean(line.ledger_id);
      if (line.ledger_id) return false;
      if (filter === 'unmatched') return true;
      if (isSignedOff(data, line)) return false;
      return filter === 'suggested' ? suggestionFor.has(line.id) : ruleFor.has(line.id);
    });
    const editable = new Set(
      visible.filter((line) => !line.ledger_id && !isSignedOff(data, line)).map((line) => line.id),
    );
    return {
      statementLines: visible,
      suggestions: (data?.suggestions ?? []).filter((s) => editable.has(s.statement_line_id)),
      ruleMatches: (data?.rule_matches ?? []).filter((m) => editable.has(m.statement_line_id)),
      unmatchedIds: [...editable],
    };
  }, [data, decimals, filter, ruleFor, search, suggestionFor]);

  const actions = useReconciliationActions({
    accountId,
    decimals,
    range,
    onWiden: (from, to) => setParam({ from, to }),
  });
  const { busy, preview } = actions;

  const statementColumns: DataTableColumn<BankStatementLine>[] = [
    ...statementLineColumns(money),
    {
      key: 'match',
      header: 'Ledger line',
      render: (line) => {
        const suggested = suggestionFor.get(line.id);
        const candidates = line.ledger_id ? [] : ledgerCandidates(openLines, line, decimals);
        // A pick or suggestion another statement line has matched since is no longer offered.
        const stillOpen = (id: string | undefined) => (id && openIds.has(id) ? id : undefined);
        return (
          <MatchCell
            line={line}
            candidates={candidates}
            suggested={suggested}
            picked={
              stillOpen(picks[line.id]) ?? stillOpen(suggested) ?? candidates[0]?.ledger_id ?? ''
            }
            rule={ruleFor.get(line.id)}
            pending={busy.has(line.id)}
            signedOff={isSignedOff(data, line)}
            canWrite={canWrite}
            money={money}
            onPick={(ledgerId) => setPicks((p) => ({ ...p, [line.id]: ledgerId }))}
            onMatch={(ledgerId) => void actions.match(line, ledgerId)}
            onPostByRule={(rule) => void actions.postByRule([rule])}
            onMore={() => setSheet(line)}
            onUnmatch={() => void actions.unmatch(line)}
          />
        );
      },
    },
  ];

  const ledgerColumns = ledgerLineColumns(money);

  const tilesLoading = recon.loading && !data;
  const accountName = accountLabel(account);
  const cardPayouts = account?.['account_type'] === 'asset';
  const filtered = filter !== 'all' || Boolean(search.trim());
  const query = new URLSearchParams(params);
  query.set('account', accountId);
  if (range) {
    query.set('from', range.from);
    query.set('to', range.to);
  }

  return (
    <ErpPage
      size="large"
      icon={LandmarkIcon}
      eyebrow="Finance"
      title="Bank reconciliation"
      description="Import a bank or card statement, then match each of its lines to what the books say. What stays unmatched is the difference to explain."
      actions={
        <>
          {canWrite && accountId && (
            <>
              <input
                ref={fileRef}
                type="file"
                accept=".csv,text/csv"
                className="sr-only"
                tabIndex={-1}
                aria-hidden="true"
                onChange={(e) => void actions.onFile(e)}
              />
              <Btn
                variant="primary"
                icon={<FileUpIcon className="size-3.5" />}
                onClick={() => fileRef.current?.click()}
                disabled={actions.importing}
              >
                Import statement
              </Btn>
              {cardPayouts && (
                <Btn
                  icon={<CreditCardIcon className="size-3.5" />}
                  onClick={() => setSheet('payout')}
                >
                  Card payout
                </Btn>
              )}
            </>
          )}
          {canWrite && accountId && (
            <ButtonLink
              to={financePath('bank-sign-off', {
                account: accountId,
                from: range?.from,
                date: range ? (range.to < today ? range.to : today) : undefined,
              })}
              icon={<StampIcon className="size-3.5" />}
            >
              Sign off
            </ButtonLink>
          )}
          {data && (
            <ReportCsvButton
              title={`Bank reconciliation ${accountName} ${data.from} ${data.to}`}
              label={filtered ? 'Filtered CSV' : 'CSV'}
              accessibleLabel={filtered ? 'Download filtered statement lines as CSV' : undefined}
              header={['Date', 'Description', 'Reference', 'Amount', 'Matched journals']}
              rows={() =>
                statementLines.map((l) => [
                  l.statement_date.slice(0, 10),
                  l.description,
                  l.reference,
                  l.amount.toFixed(decimals),
                  (l.matches ?? []).map((m) => m.journal_number).join(' '),
                ])
              }
              disabled={statementLines.length === 0}
            />
          )}
          <RefreshButton
            updatedAt={[accounts.updatedAt, ...(accountId && range ? [recon.updatedAt] : [])]}
            loading={recon.loading || accounts.loading}
            onClick={() => {
              accounts.reload();
              recon.reload();
            }}
          />
        </>
      }
    >
      {accounts.error && !accounts.data ? (
        <LoadFailed
          title="Could not load the bank accounts"
          error={accounts.error}
          onRetry={accounts.reload}
        />
      ) : accounts.data && accountList.length === 0 ? (
        <ErpEmpty
          className="py-3"
          icon={<LandmarkIcon />}
          title="No bank or cash account"
          hint="Add an active asset account with the Cash & bank subtype, or a liability account with the Company credit card subtype, in the chart of accounts, then reconcile it here."
          action={
            <ButtonLink variant="primary" to={financePath('accounts')}>
              Chart of accounts
            </ButtonLink>
          }
        />
      ) : (
        <ErpStack>
          <ErpStack tight>
            <ErpToolbar
              label="Account picker"
              align="end"
              start={
                <Field label="Account" dense className="w-full sm:w-72">
                  <select
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={accountId}
                    onChange={(e) => {
                      setSearch('');
                      setParam({ account: e.target.value }, { push: true });
                    }}
                    disabled={!accounts.data}
                  >
                    {accountList.map((a) => (
                      <option key={String(a.id)} value={String(a.id)}>
                        {accountLabel(a)}
                      </option>
                    ))}
                  </select>
                </Field>
              }
            />
            <PeriodControls period={period} withCompare={false} />
            {data?.signed_off_to && (
              <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                Signed off to {dayMediumLabel(data.signed_off_to)}.{' '}
                <Link
                  to={financePath('bank-sign-offs')}
                  className={cn(
                    focusRing,
                    'rounded font-medium text-[var(--eh-ink)] hover:underline',
                  )}
                >
                  Signed-off statements
                </Link>
              </p>
            )}
          </ErpStack>

          {actions.parseError && <Notice>{actions.parseError}</Notice>}
          {preview && (
            <StatementImportPreview
              preview={preview}
              accountName={accountName}
              importing={actions.importing}
              money={money}
              onSwap={actions.swapPreview}
              onCancel={actions.cancelPreview}
              onImport={() => void actions.importPreview()}
            />
          )}

          {data && recon.lastError && (
            <RefreshFailed
              quiet
              what="the reconciliation"
              error={recon.lastError}
              onRetry={recon.reload}
            />
          )}
          {tilesLoading ? (
            <KpiStripSkeleton count={5} />
          ) : data ? (
            <ReconciliationKpis data={data} summary={summary} busy={recon.loading} money={money} />
          ) : null}

          {data && summary.statementLines > 0 && (
            <ReconciliationProgressBar
              matched={summary.matched}
              statementLines={summary.statementLines}
              progress={progress}
              unmatchedStatement={Number(data.unmatched_statement) || 0}
              unmatchedLedger={Number(data.unmatched_ledger) || 0}
              money={money}
            />
          )}

          {recon.error && !data ? (
            <LoadFailed
              title="Could not load the reconciliation"
              error={recon.error}
              onRetry={recon.reload}
            />
          ) : (
            <>
              <ErpSection
                title="Statement lines"
                count={data ? statementLines.length : undefined}
                landmark
                resetKeys={[accountId, range?.from, range?.to]}
                actions={
                  <>
                    {canWrite && suggestions.length > 0 && (
                      <Btn
                        size="xs"
                        variant="primary"
                        icon={<CheckCheckIcon className="size-3" />}
                        disabled={busy.size > 0 && !actions.accepting}
                        loading={actions.accepting}
                        onClick={() => void actions.acceptSuggestions(suggestions)}
                      >
                        Accept {countOf(suggestions.length, 'suggestion')}
                      </Btn>
                    )}
                    {canWrite && ruleMatches.length > 1 && (
                      <Btn
                        size="xs"
                        icon={<BookCheckIcon className="size-3" />}
                        disabled={busy.size > 0}
                        onClick={() => setPosting('ask')}
                      >
                        Post {countOf(ruleMatches.length, 'line')} by rule
                      </Btn>
                    )}
                    {canWrite && filter === 'unmatched' && unmatchedIds.length > 0 && (
                      <Btn
                        size="xs"
                        variant="quiet"
                        icon={<Trash2Icon className="size-3" />}
                        onClick={() => setRemoving('ask')}
                      >
                        Remove {countOf(unmatchedIds.length, 'line')}
                      </Btn>
                    )}
                    <Segments<LineFilter>
                      label="Statement lines"
                      options={[
                        { value: 'all', label: 'All', count: summary.statementLines },
                        {
                          value: 'unmatched',
                          label: 'Unmatched',
                          count: summary.unmatchedStatementLines,
                          tone: 'warn',
                        },
                        {
                          value: 'matched',
                          label: 'Matched',
                          count: summary.matched,
                          tone: 'good',
                        },
                        { value: 'suggested', label: 'Suggestions', count: suggestionFor.size },
                        { value: 'rules', label: 'Bank rules', count: ruleFor.size },
                      ]}
                      value={filter}
                      onChange={(next) => setParam({ lines: next === 'all' ? '' : next })}
                    />
                  </>
                }
              >
                <div className="border-b border-edge px-[var(--erp-panel-pad,0.75rem)] py-2">
                  <SearchField
                    label="Find statement lines"
                    value={search}
                    onChange={setSearch}
                    onClear={() => setSearch('')}
                    autoComplete="off"
                    placeholder="Description, reference, date, amount or journal"
                    className="w-full sm:max-w-md"
                    slashFocus
                  />
                </div>
                <DataTable
                  label="Statement lines"
                  columns={statementColumns}
                  rows={statementLines}
                  rowKey={(l) => l.id}
                  loading={recon.loading}
                  failed={recon.error !== null}
                  empty={
                    filtered && summary.statementLines > 0
                      ? noMatchesEmpty({
                          title:
                            search.trim() || (filter !== 'matched' && filter !== 'unmatched')
                              ? 'No matching statement lines'
                              : `No ${filter} statement lines`,
                          hint: search.trim()
                            ? 'Try another search or show all lines in this period.'
                            : 'Choose another filter or show all lines in this period.',
                          onClear: () => {
                            setSearch('');
                            setParam({ lines: '' });
                          },
                          clearLabel: 'Show all lines',
                        })
                      : {
                          icon: <FileUpIcon />,
                          title: 'No statement lines in this period',
                          hint: canWrite
                            ? 'Import the bank statement as CSV: a date, a description, and an amount (or debit and credit columns).'
                            : 'Statement lines appear once someone imports the bank statement.',
                        }
                  }
                />
              </ErpSection>
              <ErpSection
                title="Ledger lines on this account"
                count={data ? (data.ledger_lines ?? []).length : undefined}
                landmark
                resetKeys={[accountId, range?.from, range?.to]}
              >
                <DataTable
                  label="Ledger lines on this account"
                  columns={ledgerColumns}
                  rows={data?.ledger_lines ?? []}
                  rowKey={(l) => l.ledger_id}
                  loading={recon.loading}
                  failed={recon.error !== null}
                  empty={{
                    icon: <BookOpenTextIcon />,
                    title: 'Nothing posted to this account in the period',
                    hint: 'Payments, expenses, and transfers through the account post here.',
                  }}
                />
              </ErpSection>
              {(data?.earlier_lines ?? []).length > 0 && (
                <ErpSection
                  title="Earlier ledger lines not on a statement yet"
                  count={(data?.earlier_lines ?? []).length}
                  landmark
                  resetKeys={[accountId, range?.from]}
                >
                  <DataTable
                    label="Earlier ledger lines not on a statement yet"
                    columns={ledgerColumns}
                    rows={data?.earlier_lines ?? []}
                    rowKey={(l) => l.ledger_id}
                    empty={{ icon: <BookOpenTextIcon />, title: 'Nothing is waiting' }}
                  />
                </ErpSection>
              )}
            </>
          )}
        </ErpStack>
      )}
      {sheet && (
        <StatementLineSheet
          line={sheet === 'payout' ? null : sheet}
          accountId={accountId}
          open={openLines}
          cardPayouts={cardPayouts}
          today={today}
          decimals={decimals}
          money={money}
          query={query.toString()}
          onRemove={(line) => actions.remove([line.id])}
          onClose={() => setSheet(null)}
          onSaved={() => {
            setSheet(null);
            actions.refresh();
          }}
        />
      )}
      <ConfirmDialog
        open={posting !== null}
        title={`Post ${countOf(ruleMatches.length, 'statement line')} by rule?`}
        body={`Each line is posted to the account its rule names and matched: ${ruleSummary(ruleMatches)}. Unmatching a line takes its posting back.`}
        confirmLabel="Post lines"
        busyLabel="Posting…"
        busy={posting === 'busy'}
        onClose={() => setPosting(null)}
        onConfirm={() => {
          setPosting('busy');
          void actions.postByRule(ruleMatches).then(() => setPosting(null));
        }}
      />
      <ConfirmDialog
        open={removing !== null}
        title={`Remove ${countOf(unmatchedIds.length, 'unmatched statement line')}?`}
        body="Use this when the wrong file was imported. The lines are taken off the statement; nothing in the books changes, and importing a file again brings its lines back."
        confirmLabel="Remove lines"
        busyLabel="Removing…"
        busy={removing === 'busy'}
        onClose={() => setRemoving(null)}
        onConfirm={() => {
          setRemoving('busy');
          void actions.remove(unmatchedIds).then(() => setRemoving(null));
        }}
      />
    </ErpPage>
  );
}
