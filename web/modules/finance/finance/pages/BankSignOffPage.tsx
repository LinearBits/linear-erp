import { useMemo, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { BookOpenTextIcon, StampIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  focusRing,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { countOf, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { DataTable } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import {
  balanceMinor,
  signOffFigures,
  type BankSignOffPreview,
  type OutstandingBankLine,
} from '../lib/bankSignOff';
import { currencyDecimals } from '../lib/bankStatement';
import { financePath, journalPath, recordPath } from '../lib/links';
import { companyDay, monthStart } from '../lib/periods';
import { MoneyAccountSelect } from '../components/MoneyAccountSelect';
import { Notice } from '../components/Notice';
import { PanelSkeleton } from '../components/ReportParts';
import { EarlierLines, SignOffSteps, SignOffSums } from '../components/SignOffParts';
import { useAccounts } from '../components/useAccounts';
import { useUrlParams } from '../components/useUrlParams';

const LINK = cn(focusRing, 'rounded font-medium text-[var(--eh-ink)] hover:underline');
const isDay = (value: string) => /^\d{4}-\d{2}-\d{2}$/.test(value);

/**
 * Signs a bank or card statement off (`getBankSignOff`,
 * `completeBankSignOff`): the statement's balances against the books on its
 * last day, and what explains the gap. An account's first sign-off also asks
 * for the opening balance; later ones start where the last ended. What a card
 * company is owed is negative in the books and shown here as an amount owed.
 */
export default function BankSignOffPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const can = useErpCan();
  const currency = useErpCurrency();
  const decimals = currencyDecimals(currency);
  const today = companyDay(useErpCompany()?.timezone);
  const [params, setParam] = useUrlParams();
  const accountId = params.get('account') ?? '';
  const date = params.get('date') ?? '';
  const from = params.get('from') ?? '';
  const accounts = useAccounts();
  const account = accounts.data?.items.find((a) => a.id === accountId);
  const owed = account?.['account_type'] === 'liability';
  const sign = owed ? -1 : 1;
  const money = (value: number) => formatMoney(value * sign + 0, currency);

  const [opening, setOpening] = useState('');
  const [closing, setClosing] = useState('');
  const [notes, setNotes] = useState('');
  const [earlier, setEarlier] = useState<ReadonlySet<string>>(new Set());
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const start = isDay(from) ? from : isDay(date) ? monthStart(date) : '';
  const preview = useErpResource<BankSignOffPreview>(
    accountId && isDay(date) ? `fn:getBankSignOff:${accountId}:${start}:${date}` : null,
    (signal) =>
      callErpFunction(
        'getBankSignOff',
        { account_id: accountId, statement_date: date, period_start: start },
        signal,
      ),
  );
  const data = preview.data;
  const typed = {
    opening: opening.trim() ? balanceMinor(opening, decimals) : null,
    closing: closing.trim() ? balanceMinor(closing, decimals) : null,
  };
  const asBooked = (value: number | null) => (value === null ? null : value * sign + 0);
  const figures = data
    ? signOffFigures(
        data,
        { opening: asBooked(typed.opening), closing: asBooked(typed.closing) },
        earlier,
        decimals,
      )
    : null;
  const openingKnown = Boolean(data?.previous) || typed.opening !== null;
  const outstanding = useMemo<readonly OutstandingBankLine[]>(
    () => [
      ...(data?.earlier ?? []).filter((l) => earlier.has(l.ledger_id)),
      ...(data?.outstanding ?? []),
    ],
    [data, earlier],
  );
  const changed = () => {
    setEarlier(new Set());
    setError(null);
  };

  const signOff = async () => {
    if (!data || !figures?.ready || saving) return;
    setSaving(true);
    setError(null);
    try {
      const done = await callErpFunction<{ id?: string }>('completeBankSignOff', {
        account_id: accountId,
        statement_date: date,
        closing_balance: figures.closing,
        ...(data.previous
          ? {}
          : {
              period_start: start,
              opening_balance: figures.opening,
              earlier_ledger_ids: [...earlier],
            }),
        ...(notes.trim() ? { notes: notes.trim() } : {}),
      });
      for (const prefix of [
        'entity:BankSignOff:',
        'fn:getBankSignOff:',
        'fn:getBankReconciliation:',
      ])
        invalidateErpResources(prefix);
      toast.push('Statement signed off', 'success');
      void navigate(
        done.id ? recordPath('finance', 'bank-sign-offs', done.id) : financePath('bank-sign-offs'),
      );
    } catch (err) {
      setError(
        err instanceof Error && err.message ? err.message : 'Could not sign the statement off.',
      );
      preview.reload();
    } finally {
      setSaving(false);
    }
  };

  const reconcilePath = financePath('bank-reconciliation', {
    account: accountId,
    from: data?.period_start,
    to: data?.statement_date,
  });

  return (
    <ErpPage
      size="default"
      icon={StampIcon}
      eyebrow="Finance"
      title="Sign off a statement"
      description="Confirm that a bank or card statement and your books agree on its last day. A signed-off statement cannot change until someone reopens it."
      actions={
        can('journalentry:create') && figures ? (
          <Btn
            variant="primary"
            icon={<StampIcon className="size-3.5" />}
            disabled={!figures.ready}
            loading={saving}
            onClick={() => void signOff()}
          >
            {saving ? 'Signing off…' : 'Sign off'}
          </Btn>
        ) : undefined
      }
    >
      <ErpStack>
        {error && <Notice>{error}</Notice>}
        <ErpSection title="The statement" padded collapsible={false}>
          <ErpGrid min="12rem" fit>
            <Field label="Account" required>
              <MoneyAccountSelect
                use="reconcile"
                value={accountId}
                empty="Choose an account"
                onChange={(id) => {
                  setParam({ account: id });
                  setOpening('');
                  setClosing('');
                  changed();
                }}
              />
            </Field>
            <Field label="Last day of the statement" required>
              <TextInput
                type="date"
                max={today}
                value={date}
                onChange={(e) => {
                  setParam({ date: e.target.value });
                  changed();
                }}
              />
            </Field>
            {data && !data.previous && (
              <>
                <Field
                  label="First day"
                  required
                  hint="Nothing is signed off on this account yet, so say where to begin."
                >
                  <TextInput
                    type="date"
                    max={date}
                    value={start}
                    onChange={(e) => {
                      setParam({ from: e.target.value });
                      changed();
                    }}
                  />
                </Field>
                <Field
                  label={owed ? 'Owed on the first day' : 'Opening balance'}
                  required
                  error={
                    opening.trim() && typed.opening === null
                      ? 'Enter the balance as a number.'
                      : undefined
                  }
                  hint={owed ? 'As the statement shows it.' : 'Below zero for an overdraft.'}
                >
                  <TextInput
                    inputMode="decimal"
                    autoComplete="off"
                    value={opening}
                    onChange={(e) => setOpening(e.target.value)}
                  />
                </Field>
              </>
            )}
            {data && (
              <Field
                label={owed ? 'Owed on the last day' : 'Closing balance'}
                required
                error={
                  closing.trim() && typed.closing === null
                    ? 'Enter the balance as a number.'
                    : undefined
                }
                hint="As the statement shows it."
              >
                <TextInput
                  inputMode="decimal"
                  autoComplete="off"
                  value={closing}
                  onChange={(e) => setClosing(e.target.value)}
                />
              </Field>
            )}
          </ErpGrid>
          {data?.previous && (
            <p className={cn(chromeText.xs, 'm-0 mt-2 text-ink3')}>
              Continues from the statement signed off on{' '}
              <Link to={recordPath('finance', 'bank-sign-offs', data.previous.id)} className={LINK}>
                {dayMediumLabel(data.previous.statement_date.slice(0, 10))}
              </Link>
              .
            </p>
          )}
        </ErpSection>

        {preview.error && !data ? (
          <LoadFailed
            title="Could not read the statement"
            error={preview.error}
            onRetry={preview.reload}
          />
        ) : preview.loading && !data && accountId && isDay(date) ? (
          <PanelSkeleton label="Reading the statement and the books" lines={5} />
        ) : !data || !figures ? (
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
            Choose the account and the statement’s last day to compare it with the books.
          </p>
        ) : (
          <>
            <ErpGrid min="20rem" fit>
              <ErpSection title="What has to agree" collapsible={false}>
                <SignOffSteps
                  steps={[
                    {
                      key: 'matched',
                      title: 'Every statement line is matched',
                      done: figures.matched,
                      detail: figures.matched ? (
                        `${countOf(data.statement_lines, 'line')} from ${dayMediumLabel(data.period_start)}.`
                      ) : (
                        <>
                          {countOf(data.unmatched_lines, 'line is', 'lines are')} not matched yet.{' '}
                          <Link to={`${reconcilePath}&lines=unmatched`} className={LINK}>
                            Match or post them
                          </Link>
                        </>
                      ),
                    },
                    {
                      key: 'statement',
                      title: 'The statement adds up',
                      done: openingKnown && typed.closing !== null ? figures.addsUp : null,
                      detail:
                        !openingKnown || typed.closing === null
                          ? 'Enter the balances the statement shows.'
                          : figures.addsUp
                            ? 'The opening balance and the lines come to the closing balance.'
                            : `The opening balance and the lines come to ${money(figures.expected)}. A line is missing, or was imported twice.`,
                    },
                    {
                      key: 'books',
                      title: 'The books agree',
                      done: openingKnown ? figures.booksAgree : null,
                      detail: !openingKnown
                        ? 'Enter the opening balance first.'
                        : figures.booksAgree
                          ? 'What is not on the statement yet explains the book balance.'
                          : data.previous || (data.earlier ?? []).length === 0
                            ? `${money(figures.difference)} is not explained. Look for something posted to the account that never moved, or a wrong opening balance.`
                            : `${money(figures.difference)} is not explained. Tick the older lines the bank had not shown yet, or correct the opening balance.`,
                    },
                  ]}
                />
              </ErpSection>
              <ErpSection title="The figures" collapsible={false}>
                <SignOffSums
                  rows={[
                    {
                      label: owed ? 'Owed at the start' : 'Opening balance',
                      value: openingKnown ? money(figures.opening) : '—',
                    },
                    { label: 'Statement lines', value: money(data.statement_total) },
                    {
                      label: owed ? 'Owed on the statement' : 'Balance on the statement',
                      value: openingKnown ? money(figures.expected) : '—',
                      total: true,
                    },
                    { label: 'Not on the statement yet', value: money(figures.outstanding) },
                    {
                      label: 'Not explained',
                      value: openingKnown ? money(figures.difference) : '—',
                      warn: openingKnown && figures.difference !== 0,
                    },
                    {
                      label: owed ? 'Owed in the books' : 'Balance in the books',
                      value: money(data.book_balance),
                      total: true,
                    },
                  ]}
                />
              </ErpSection>
            </ErpGrid>
            {!data.previous && (data.earlier ?? []).length > 0 && (
              <EarlierLines
                lines={data.earlier ?? []}
                ticked={earlier}
                startDay={data.period_start}
                money={money}
                onToggle={(id) =>
                  setEarlier((current) => {
                    const next = new Set(current);
                    if (!next.delete(id)) next.add(id);
                    return next;
                  })
                }
              />
            )}
            <ErpSection
              title="Ledger lines not on the statement yet"
              count={outstanding.length}
              landmark
            >
              <DataTable<OutstandingBankLine>
                label="Ledger lines not on the statement yet"
                columns={[
                  {
                    key: 'date',
                    header: 'Date',
                    render: (l) => dayMediumLabel(l.date.slice(0, 10)) || '—',
                  },
                  {
                    key: 'journal',
                    header: 'Journal',
                    render: (l) => (
                      <Link to={journalPath(l.journal_id)} className={cn(LINK, 'font-mono')}>
                        {l.journal_number || 'Journal'}
                      </Link>
                    ),
                  },
                  {
                    key: 'description',
                    header: 'Description',
                    render: (l) =>
                      l.later ? `${l.description} (booked after the statement)` : l.description,
                  },
                  {
                    key: 'amount',
                    header: 'Amount',
                    align: 'right',
                    render: (l) => money(l.amount),
                  },
                ]}
                rows={outstanding}
                rowKey={(l) => l.ledger_id}
                empty={{
                  icon: <BookOpenTextIcon />,
                  title: 'The statement shows everything in the books',
                }}
              />
            </ErpSection>
            {can('journalentry:create') && (
              <ErpSection title="Notes" padded collapsible={false}>
                <Field label="Notes for whoever reads this later">
                  <TextArea
                    placeholder="One check from last month is still not cashed."
                    rows={2}
                    value={notes}
                    onChange={(e) => setNotes(e.target.value)}
                  />
                </Field>
              </ErpSection>
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
