import { useEffect, useMemo, useRef, useState } from 'react';
import {
  CalendarCheck2Icon,
  CheckCircle2Icon,
  LockIcon,
  LockOpenIcon,
  RotateCcwIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  EmptyStatePresentational,
  Field,
  INPUT_CLS,
  TextConfirmDialog,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { collectPages } from '@erp/kit/collectPages';
import type { ErpFieldOption } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { ButtonLink } from '@erp/components/ButtonLink';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { rescueFocus } from '@erp/components/focusRescue';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import {
  ErpColumns,
  ErpEmpty,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
} from '@erp/components/PageKit';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ReportCsvButton } from '@erp/components/ReportCsvButton';
import { RefreshButton } from '@erp/components/RefreshButton';
import { ConfirmDialog } from '@erp/components/Sheet';
import { fiscalPeriodsSurface } from '../surfaces/setupSurfaces';
import { financePath } from '../lib/links';
import { closeSummary, defaultClosePeriod, periodActions, readPeriods } from '../lib/periodClose';
import { companyDay, rangeTitle } from '../lib/periods';
import { num } from '../lib/statements';
import { CHECK_STATES, CloseChecklist } from '../components/CloseChecklist';
import { Notice } from '../components/Notice';
import { CloseProgress, PeriodList, UnpostedJournals } from '../components/PeriodCloseParts';
import { PanelSkeleton } from '../components/ReportParts';
import { useCloseChecks } from '../components/useCloseChecks';
import { useUrlParams } from '../components/useUrlParams';

const STATUS_OPTIONS: readonly ErpFieldOption[] =
  fiscalPeriodsSurface.fields.find((f) => f.key === 'status')?.options ?? [];

type Step = 'close' | 'lock';

/**
 * The close of a fiscal period: a checklist of what is still loose in it
 * (unposted journals, till sales waiting to post, unapproved expenses, the
 * trial balance, the receivables and payables subledgers, depreciation, the
 * bank), then closing, reopening, or locking the period.
 */
export default function PeriodClosePage() {
  const toast = useToast();
  const can = useErpCan();
  const today = companyDay(useErpCompany()?.timezone);
  const [params, setParam] = useUrlParams();
  const canAdmin = can('fiscalperiod:admin');
  const [confirm, setConfirm] = useState<{ step: Step; periodId: string } | null>(null);
  const [reason, setReason] = useState('');
  const [working, setWorking] = useState<'move' | 'retry' | null>(null);
  const busy = working !== null;
  const reopening = working === 'move' && confirm === null;
  const statusRef = useRef<HTMLParagraphElement>(null);
  const focusAfterMove = useRef(false);
  const [error, setError] = useState<string | null>(null);
  const [hideDone, setHideDone] = useScreenPref<boolean>('hideDoneChecks', false);

  const [query, setQuery] = useState('');
  const [state, setState] = useState('');
  const periodsRes = useReviewResource('entity:FiscalPeriod:finance-close', (signal) =>
    collectPages((page, size) =>
      listEntities('FiscalPeriod', {
        sort: '-start_date',
        page,
        size,
        fields: ['id', 'name', 'fiscal_year', 'start_date', 'end_date', 'status', 'closed_at'],
        signal,
      }),
    ),
  );
  const periodError = periodsRes.error || periodsRes.lastError;
  const periods = useMemo(() => readPeriods(periodsRes.data?.items), [periodsRes.data]);
  const picked = params.get('period') ?? '';
  const period = picked
    ? (periods.find((p) => p.id === picked) ?? null)
    : defaultClosePeriod(periods, today);
  const index = periods.findIndex((p) => p.id === period?.id);
  const pickPeriod = (id?: string) => {
    if (!busy && id) setParam({ period: id }, { push: true });
  };
  const actions = period ? periodActions(period.status) : [];
  const activeConfirm =
    canAdmin &&
    !periodError &&
    confirm &&
    period?.id === confirm.periodId &&
    actions.includes(confirm.step)
      ? confirm.step
      : null;
  useEffect(() => {
    setConfirm(null);
    setReason('');
    setError(null);
    setQuery('');
    setState('');
  }, [period?.id]);
  useEffect(() => {
    if (confirm && !activeConfirm) setConfirm(null);
  }, [confirm, activeConfirm]);
  const close = useCloseChecks(period, today);
  const { checks, journals } = close;
  const summary = closeSummary(checks);
  const term = query.trim().toLowerCase();
  const shownChecks = checks.filter(
    (check) =>
      (!hideDone || check.state !== 'ok') &&
      (!state || check.state === state) &&
      (!term || (check.title + ' ' + check.detail).toLowerCase().includes(term)),
  );

  useEffect(() => {
    if (!focusAfterMove.current) return;
    focusAfterMove.current = false;
    rescueFocus(statusRef);
  }, [period?.status]);

  const reloadAll = () => {
    periodsRes.reload();
    close.reload();
  };

  const move = async (
    fn: 'closeFiscalPeriod' | 'reopenFiscalPeriod' | 'lockFiscalPeriod',
    done: string,
  ) => {
    if (!period || !canAdmin || busy || periodError) return;
    if (
      fn === 'reopenFiscalPeriod'
        ? !actions.includes('reopen') || !reason.trim()
        : activeConfirm !== (fn === 'lockFiscalPeriod' ? 'lock' : 'close')
    )
      return;
    setWorking('move');
    setError(null);
    try {
      await callErpFunction(fn, {
        period_id: period.id,
        ...(fn === 'reopenFiscalPeriod' ? { reason: reason.trim() } : {}),
      });
      invalidateErpResources('entity:FiscalPeriod:');
      if (fn === 'closeFiscalPeriod') {
        // Closing revalues open foreign-currency items into the period.
        for (const prefix of [
          'entity:JournalEntry:',
          'entity:TransactionLedger:',
          'fn:getTrialBalance:',
          'fn:getBalanceSheet:',
          'fn:getProfitLoss:',
        ]) {
          invalidateErpResources(prefix);
        }
      }
      setReason('');
      focusAfterMove.current = true;
      setConfirm(null);
      toast.push(done, 'success');
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The period did not change.');
      setConfirm(null);
    } finally {
      setWorking(null);
    }
  };

  const retrySaleJournals = async () => {
    if (busy || !can('journalentry:create')) return;
    setWorking('retry');
    setError(null);
    try {
      const result = await callErpFunction<Record<string, unknown>>('retryPendingSaleJournals', {});
      invalidateErpResources('fn:listPendingSaleJournals:');
      invalidateErpResources('entity:JournalEntry:');
      const stillPending = num(result?.['still_pending']);
      toast.push(
        `Sale journals: ${formatCount(num(result?.['posted']))} posted, ${formatCount(stillPending)} still waiting`,
        stillPending > 0 ? 'warn' : 'success',
      );
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The retry failed.');
    } finally {
      setWorking(null);
    }
  };

  const unsettled = summary.total - summary.done;
  const statusOption = STATUS_OPTIONS.find((o) => o.value === period?.status);
  const unposted = journals.data?.items ?? [];

  return (
    <ErpPage
      icon={CalendarCheck2Icon}
      eyebrow="Finance"
      title="Period close"
      description="Review what is still loose in a fiscal period, then close it. A closed period takes postings only from finance administrators; a locked one takes none."
      actions={
        <>
          <ButtonLink size="sm" variant="quiet" to={financePath('fiscal-periods')}>
            All periods
          </ButtonLink>
          <RefreshButton
            loading={periodsRes.loading || close.loading}
            onClick={reloadAll}
            updatedAt={[periodsRes.updatedAt, ...close.readTimes]}
          />
        </>
      }
    >
      {periodError && !periodsRes.data ? (
        <LoadFailed
          title="Could not load the fiscal periods"
          error={periodError}
          onRetry={periodsRes.reload}
        />
      ) : periodsRes.data && periods.length === 0 ? (
        <EmptyStatePresentational
          icon={CalendarCheck2Icon}
          title={
            can('fiscalperiod:create') ? 'Add your first fiscal period' : 'No fiscal periods yet'
          }
          description={
            can('fiscalperiod:create')
              ? 'Add the months of the fiscal year, then close each one as it ends.'
              : 'The months of the fiscal year show here, to review and close as each one ends.'
          }
        >
          {can('fiscalperiod:create') && (
            <ButtonLink variant="primary" to={financePath('fiscal-periods', { new: '1' })}>
              Add a fiscal period
            </ButtonLink>
          )}
        </EmptyStatePresentational>
      ) : (
        <ErpColumns template="16rem minmax(0, 1fr)">
          <ErpSection title="Periods" count={periodsRes.data ? periods.length : undefined} landmark>
            {periodsRes.data?.truncated && (
              <Notice tone="warn" size="xs">
                Showing the latest {formatCount(periods.length)} of{' '}
                {formatCount(periodsRes.data.total)} periods. Open All periods to find older
                records.
              </Notice>
            )}
            {periodError && (
              <Notice tone="warn" size="xs">
                Period statuses could not be refreshed. Refresh before changing a period.
              </Notice>
            )}
            {period && (
              <ErpToolbar
                label="Adjacent periods"
                start={
                  <>
                    <Btn
                      size="sm"
                      disabled={busy || !periods[index + 1]}
                      onClick={() => pickPeriod(periods[index + 1]?.id)}
                    >
                      Previous period
                    </Btn>
                    <Btn
                      size="sm"
                      disabled={busy || !periods[index - 1]}
                      onClick={() => pickPeriod(periods[index - 1]?.id)}
                    >
                      Next period
                    </Btn>
                  </>
                }
              />
            )}
            {periodsRes.data ? (
              <PeriodList
                periods={periods}
                activeId={period?.id}
                statusOptions={STATUS_OPTIONS}
                disabled={busy}
                onPick={pickPeriod}
              />
            ) : (
              <PanelSkeleton label="Loading the fiscal periods" lines={6} />
            )}
          </ErpSection>

          {picked && periodsRes.data && !period && (
            <ErpEmpty
              icon={<CalendarCheck2Icon />}
              title="The requested period is unavailable"
              hint="Choose a period from the list to review its dates and checklist."
              action={
                <Btn
                  size="sm"
                  variant="quiet"
                  onClick={() => setParam({ period: '' }, { push: true })}
                >
                  Show default period
                </Btn>
              }
            />
          )}
          {period && (
            <ErpStack className="min-w-0">
              <ErpSection
                id="period"
                title={period.name}
                actions={statusOption ? <StatusChip option={statusOption} /> : undefined}
                padded
                landmark
                resetKeys={[period.id]}
              >
                <ErpStack tight>
                  <p
                    ref={statusRef}
                    tabIndex={-1}
                    className={cn(chromeText.sm, 'm-0 rounded-sm text-ink2')}
                  >
                    {rangeTitle(period.start, period.end)}
                    {period.status !== 'open' && ' · the books for this period are closed.'}
                  </p>
                  <CloseProgress summary={summary} />
                  {error && <Notice>{error}</Notice>}
                  {canAdmin && !periodError && actions.length > 0 && (
                    <ErpToolbar
                      label="Period actions"
                      align="end"
                      print="hide"
                      start={
                        <>
                          {actions.includes('close') && (
                            <Btn
                              variant="primary"
                              icon={<LockIcon className="size-3.5" />}
                              onClick={() => setConfirm({ step: 'close', periodId: period.id })}
                              disabled={busy}
                            >
                              Close period
                            </Btn>
                          )}
                          {actions.includes('reopen') && (
                            <>
                              <Field
                                label="Why reopen it?"
                                hint="Required before the period can be reopened."
                                dense
                                required
                                className="w-full sm:w-64"
                              >
                                <TextInput
                                  placeholder="A supplier bill for this month arrived late."
                                  value={reason}
                                  onChange={(e) => setReason(e.target.value)}
                                  onKeyDown={(e) => {
                                    if (e.key !== 'Enter' || busy || !reason.trim()) return;
                                    e.preventDefault();
                                    void move('reopenFiscalPeriod', 'Period reopened');
                                  }}
                                />
                              </Field>
                              <Btn
                                variant="ghost"
                                icon={<LockOpenIcon className="size-3.5" />}
                                disabled={(busy && !reopening) || !reason.trim()}
                                loading={reopening}
                                onClick={() => void move('reopenFiscalPeriod', 'Period reopened')}
                              >
                                Reopen
                              </Btn>
                            </>
                          )}
                          {actions.includes('lock') && (
                            <Btn
                              variant="danger"
                              icon={<LockIcon className="size-3.5" />}
                              onClick={() => setConfirm({ step: 'lock', periodId: period.id })}
                              disabled={busy}
                            >
                              Lock period
                            </Btn>
                          )}
                        </>
                      }
                    />
                  )}
                  {!canAdmin && actions.length > 0 && (
                    <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
                      Only finance administrators close, reopen, and lock periods.
                    </p>
                  )}
                </ErpStack>
              </ErpSection>

              <ErpSection
                title="Close checklist"
                count={checks.length}
                landmark
                resetKeys={[period.id]}
                actions={
                  <ReportCsvButton
                    title={period.name + ' close checklist'}
                    header={['Period', 'From', 'To', 'Check', 'Status', 'Details']}
                    rows={() =>
                      shownChecks.map((check) => [
                        period.name,
                        period.start,
                        period.end,
                        check.title,
                        CHECK_STATES[check.state].label,
                        check.detail,
                      ])
                    }
                    disabled={
                      !shownChecks.length || close.loading || close.failed || Boolean(periodError)
                    }
                  />
                }
              >
                <ErpToolbar
                  label="Checklist filters"
                  start={
                    <>
                      <SearchField
                        label="Find checks"
                        placeholder="Check or details"
                        value={query}
                        onChange={setQuery}
                      />
                      <select
                        className={cn(INPUT_CLS, 'w-auto')}
                        aria-label="Check status"
                        value={state}
                        onChange={(e) => {
                          setState(e.target.value);
                          if (e.target.value === 'ok') setHideDone(false);
                        }}
                      >
                        <option value="">All checks</option>
                        {Object.entries(CHECK_STATES).map(([key, value]) => (
                          <option key={key} value={key}>
                            {value.label}
                          </option>
                        ))}
                      </select>
                      <ErpSwitch
                        checked={hideDone}
                        onChange={(hide) => {
                          setHideDone(hide);
                          if (hide && state === 'ok') setState('');
                        }}
                        label="Hide done checks"
                      />
                    </>
                  }
                />
                {close.failed && (
                  <Notice tone="warn">
                    Some checks could not be refreshed. Refresh before relying on these results.
                  </Notice>
                )}
                {close.loading ? (
                  <PanelSkeleton label="Checking the period" lines={4} />
                ) : (term || state) && !shownChecks.length ? (
                  <EmptyState
                    title="No matching checks"
                    action={
                      <Btn
                        size="sm"
                        variant="quiet"
                        onClick={() => {
                          setQuery('');
                          setState('');
                          setHideDone(false);
                        }}
                      >
                        Clear check filters
                      </Btn>
                    }
                  />
                ) : shownChecks.length === 0 && !close.failed ? (
                  <EmptyState
                    className="py-6"
                    icon={<CheckCircle2Icon />}
                    title="Every check is done."
                    action={
                      hideDone ? (
                        <Btn size="sm" variant="quiet" onClick={() => setHideDone(false)}>
                          Show done checks
                        </Btn>
                      ) : undefined
                    }
                  />
                ) : (
                  <CloseChecklist
                    checks={shownChecks}
                    extra={(check) =>
                      check.key === 'sale-journals' &&
                      check.state === 'bad' &&
                      can('journalentry:create') ? (
                        <Btn
                          size="xs"
                          variant="ghost"
                          icon={<RotateCcwIcon className="size-3" />}
                          disabled={busy && working !== 'retry'}
                          loading={working === 'retry'}
                          onClick={() => void retrySaleJournals()}
                        >
                          Retry
                        </Btn>
                      ) : null
                    }
                  />
                )}
              </ErpSection>

              {unposted.length > 0 && (
                <ErpSection
                  title="Unposted journals in the period"
                  count={journals.data?.total ?? unposted.length}
                  resetKeys={[period.id]}
                >
                  <UnpostedJournals journals={unposted} />
                </ErpSection>
              )}
            </ErpStack>
          )}
        </ErpColumns>
      )}

      <ConfirmDialog
        open={activeConfirm === 'close'}
        title={`Close ${period?.name ?? 'the period'}?`}
        body={`${unsettled > 0 ? `${countOf(unsettled, 'check')} still ${plural(unsettled, 'needs', 'need')} attention. ` : ''}Closing revalues open foreign-currency items at the period-end rates; after that only finance administrators can post into the period.`}
        confirmLabel="Close period"
        tone="primary"
        restoreFocusTo={statusRef}
        busy={busy}
        onConfirm={() => void move('closeFiscalPeriod', 'Period closed')}
        onClose={() => setConfirm(null)}
      />
      <TextConfirmDialog
        open={activeConfirm === 'lock'}
        title={`Lock ${period?.name ?? 'the period'}?`}
        confirmString={period?.name}
        description="Locking is final: nothing can post into the period again, and it cannot be reopened."
        confirmLabel="Lock period"
        restoreFocusTo={statusRef}
        loading={busy}
        onConfirm={() => void move('lockFiscalPeriod', 'Period locked')}
        onClose={() => setConfirm(null)}
      />
    </ErpPage>
  );
}
