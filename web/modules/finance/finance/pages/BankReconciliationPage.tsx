import { useMemo, useRef, useState } from 'react';
import { BookOpenTextIcon, CheckCheckIcon, FileUpIcon, LandmarkIcon } from 'lucide-react';
import { Btn, cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { countOf, formatMoney } from '@erp/kit/format';
import { callErpFunction, listEntities, type EntityPage } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCurrency } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, noMatchesEmpty } from '@erp/components/HubParts';
import { ErpEmpty, ErpSection, ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { Segments } from '@erp/components/Segments';
import {
  currencyDecimals,
  ledgerCandidates,
  reconciliationProgress,
  reconciliationSummary,
  type BankReconciliation,
  type BankStatementLine,
} from '../lib/bankStatement';
import { financePath } from '../lib/links';
import { Notice } from '../ui/Notice';
import { PeriodControls } from '../ui/PeriodControls';
import {
  ReconciliationKpis,
  ReconciliationProgressBar,
  StatementImportPreview,
} from '../ui/ReconciliationParts';
import { ledgerLineColumns, MatchCell, statementLineColumns } from '../ui/reconciliationColumns';
import { usePeriodRange } from '../ui/usePeriodRange';
import { useReconciliationActions } from '../ui/useReconciliationActions';
import { useUrlParams } from '../ui/useUrlParams';

const ACCOUNT_FIELDS = ['account_code', 'account_name', 'account_subtype', 'currency'];

type LineFilter = 'all' | 'unmatched' | 'matched';

function text(record: ErpRecord | undefined, key: string): string {
  const value = record?.[key];
  return typeof value === 'string' ? value : '';
}

/**
 * Bank reconciliation for one bank or cash account: import the bank's
 * statement, then match each statement line to the posted ledger line it
 * is (`getBankReconciliation`, `matchBankStatementLine`,
 * `unmatchBankStatementLine`), starting from the server's suggestions.
 */
export default function BankReconciliationPage() {
  const can = useErpCan();
  const currency = useErpCurrency();
  const decimals = currencyDecimals(currency);
  const money = (value: number) => formatMoney(value, currency);
  const [params, setParam] = useUrlParams();
  const period = usePeriodRange('this-month', 'off');
  const range = period.problem ? null : period.range;
  const canWrite = can('journalentry:create');
  const fileRef = useRef<HTMLInputElement>(null);
  const [picks, setPicks] = useState<Readonly<Record<string, string>>>({});
  const filter: LineFilter =
    params.get('lines') === 'matched'
      ? 'matched'
      : params.get('lines') === 'unmatched'
        ? 'unmatched'
        : 'all';

  const accounts = useErpResource<EntityPage>('entity:Account:finance-bank-accounts', (signal) =>
    listEntities('Account', {
      filter: {
        account_type: 'asset',
        account_subtype: { $in: ['cash', 'bank'] },
        is_active: true,
      },
      sort: 'account_code',
      size: 100,
      fields: ACCOUNT_FIELDS,
      signal,
    }),
  );
  const accountList = accounts.data?.items ?? [];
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
  const ledgerById = useMemo(
    () => new Map((data?.ledger_lines ?? []).map((l) => [l.ledger_id, l] as const)),
    [data?.ledger_lines],
  );
  const suggestionFor = useMemo(
    () =>
      new Map((data?.suggestions ?? []).map((s) => [s.statement_line_id, s.ledger_id] as const)),
    [data?.suggestions],
  );
  const statementLines = useMemo(
    () =>
      (data?.statement_lines ?? []).filter((l) =>
        filter === 'all' ? true : filter === 'matched' ? Boolean(l.ledger_id) : !l.ledger_id,
      ),
    [data?.statement_lines, filter],
  );

  const actions = useReconciliationActions({
    accountId,
    decimals,
    data,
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
        const candidates = line.ledger_id
          ? []
          : ledgerCandidates(data?.ledger_lines, line, decimals);
        // A pick or suggestion another statement line has matched since is no longer offered.
        const stillOpen = (id: string | undefined) =>
          id && !ledgerById.get(id)?.matched_line_id ? id : undefined;
        return (
          <MatchCell
            line={line}
            matched={line.ledger_id ? ledgerById.get(line.ledger_id) : undefined}
            candidates={candidates}
            suggested={suggested}
            picked={
              stillOpen(picks[line.id]) ?? stillOpen(suggested) ?? candidates[0]?.ledger_id ?? ''
            }
            pending={busy.has(line.id)}
            canWrite={canWrite}
            money={money}
            onPick={(ledgerId) => setPicks((p) => ({ ...p, [line.id]: ledgerId }))}
            onMatch={(ledgerId) => void actions.match(line, ledgerId)}
            onUnmatch={() => void actions.unmatch(line)}
          />
        );
      },
    },
  ];

  const ledgerColumns = ledgerLineColumns(money);

  const tilesLoading = recon.loading && !data;
  const accountName = account
    ? `${text(account, 'account_code')} ${text(account, 'account_name')}`.trim()
    : '';

  return (
    <ErpPage
      icon={LandmarkIcon}
      eyebrow="Finance"
      title="Bank reconciliation"
      description="Import a bank statement, then match each of its lines to the posted ledger line it is. What stays unmatched is the difference to explain."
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
            </>
          )}
          {data && (
            <ReportCsvButton
              title={`Bank reconciliation ${accountName} ${data.from} ${data.to}`}
              header={['Date', 'Description', 'Reference', 'Amount', 'Matched journal']}
              rows={() =>
                (data.statement_lines ?? []).map((l) => [
                  l.statement_date.slice(0, 10),
                  l.description,
                  l.reference,
                  l.amount.toFixed(decimals),
                  l.ledger_id ? (ledgerById.get(l.ledger_id)?.journal_number ?? 'Matched') : '',
                ])
              }
              disabled={(data.statement_lines ?? []).length === 0}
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
          hint="Add an active asset account with the Cash & bank subtype in the chart of accounts, then reconcile it here."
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
                <Field label="Bank account" dense className="w-full sm:w-72">
                  <select
                    className={cn(INPUT_CLS, 'erp-select')}
                    value={accountId}
                    onChange={(e) => setParam({ account: e.target.value }, { push: true })}
                    disabled={!accounts.data}
                  >
                    {accountList.map((a) => (
                      <option key={String(a.id)} value={String(a.id)}>
                        {text(a, 'account_code')} {text(a, 'account_name')}
                      </option>
                    ))}
                  </select>
                </Field>
              }
            />
            <PeriodControls period={period} withCompare={false} />
          </ErpStack>

          {actions.parseError && <Notice>{actions.parseError}</Notice>}
          {preview && (
            <StatementImportPreview
              preview={preview}
              accountName={accountName}
              importing={actions.importing}
              money={money}
              onCancel={actions.cancelPreview}
              onImport={() => void actions.importPreview()}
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
                count={data ? summary.statementLines : undefined}
                landmark
                resetKeys={[accountId, range?.from, range?.to]}
                actions={
                  <>
                    {canWrite && summary.suggested > 0 && (
                      <Btn
                        size="xs"
                        variant="primary"
                        icon={<CheckCheckIcon className="size-3" />}
                        disabled={busy.size > 0 && !actions.accepting}
                        loading={actions.accepting}
                        onClick={() => void actions.acceptAll()}
                      >
                        Accept {countOf(summary.suggested, 'suggestion')}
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
                      ]}
                      value={filter}
                      onChange={(next) => setParam({ lines: next === 'all' ? '' : next })}
                    />
                  </>
                }
              >
                <DataTable
                  label="Statement lines"
                  columns={statementColumns}
                  rows={statementLines}
                  rowKey={(l) => l.id}
                  loading={recon.loading}
                  failed={recon.error !== null}
                  empty={
                    filter !== 'all' && summary.statementLines > 0
                      ? noMatchesEmpty({
                          title: `No ${filter} statement lines`,
                          hint:
                            filter === 'unmatched'
                              ? 'Every statement line in the period is matched to the ledger.'
                              : 'No statement line in the period is matched to the ledger yet.',
                          onClear: () => setParam({ lines: '' }),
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
            </>
          )}
        </ErpStack>
      )}
    </ErpPage>
  );
}
