import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { StampIcon } from 'lucide-react';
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
import { dayMediumLabel, isIsoDay } from '@erp/kit/days';
import { countOf, formatMoney } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompany, useErpCurrency } from '@erp/hooks/useErpSession';
import { useReviewResource } from '@erp/components/useReviewResource';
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
import { financePath, recordPath } from '../lib/links';
import { companyDay, monthStart, presetRange } from '../lib/periods';
import { MoneyAccountSelect } from '../components/MoneyAccountSelect';
import { OutstandingLines } from '../components/OutstandingLines';
import { Notice } from '../components/Notice';
import { PanelSkeleton } from '../components/ReportParts';
import { EarlierLines, SignOffSteps, SignOffSums } from '../components/SignOffParts';
import { useAccounts } from '../components/useAccounts';
import { useUrlParams } from '../components/useUrlParams';

const LINK = cn(focusRing, 'rounded font-medium text-[var(--eh-ink)] hover:underline');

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
  const submitting = useRef(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const start = from || (isIsoDay(date) ? monthStart(date) : '');
  const validRange = isIsoDay(date) && date <= today && isIsoDay(start) && start <= date;
  const preview = useReviewResource<BankSignOffPreview>(
    accountId && validRange ? `fn:getBankSignOff:${accountId}:${start}:${date}` : null,
    (signal) =>
      callErpFunction(
        'getBankSignOff',
        { account_id: accountId, statement_date: date, period_start: start },
        signal,
      ),
  );
  const data = preview.data;
  const stale = Boolean(preview.error || preview.lastError || accounts.error || accounts.lastError);
  const ready = Boolean(account && !stale && !accounts.loading && !preview.loading && validRange);
  const lastMonth = presetRange('last-month', today);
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
  useEffect(() => {
    setEarlier(new Set());
    setOpening('');
    setClosing('');
    setNotes('');
    setError(null);
  }, [accountId, start, date]);

  const signOff = async () => {
    if (
      !data ||
      !figures?.ready ||
      !ready ||
      saving ||
      submitting.current ||
      !can('journalentry:create')
    )
      return;
    submitting.current = true;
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
      submitting.current = false;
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
            disabled={!figures.ready || !ready}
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
                  if (!saving) setParam({ account: id, from: '' });
                }}
              />
            </Field>
            <Field label="Last day of the statement" required>
              <TextInput
                type="date"
                max={today}
                value={date}
                disabled={saving}
                onChange={(e) =>
                  setParam({ date: e.target.value, from: from > e.target.value ? '' : from })
                }
              />
            </Field>
            <Btn
              size="sm"
              variant="quiet"
              disabled={saving}
              onClick={() => setParam({ from: lastMonth.from, date: lastMonth.to })}
            >
              Last month
            </Btn>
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
                    disabled={saving}
                    onChange={(e) => setParam({ from: e.target.value })}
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

        {date && !validRange && (
          <Notice tone="warn">
            Choose valid statement dates in order, ending today or earlier.
          </Notice>
        )}
        {stale && data && (
          <Notice tone="warn">
            The statement or account could not be refreshed. Reload before signing off.
          </Notice>
        )}
        {preview.error && !data ? (
          <LoadFailed
            title="Could not read the statement"
            error={preview.error}
            onRetry={preview.reload}
          />
        ) : preview.loading && !data && accountId && validRange ? (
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
            <OutstandingLines
              key={accountId + ':' + start + ':' + date}
              lines={outstanding}
              money={money}
              sign={sign}
              decimals={decimals}
              title={accountId + ' ' + date}
              disabled={!ready}
            />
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
