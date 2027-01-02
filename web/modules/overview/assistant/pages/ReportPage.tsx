import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import {
  CornerDownLeftIcon,
  DownloadIcon,
  FileBarChartIcon,
  KeyRoundIcon,
  LockIcon,
  RefreshCwIcon,
  SearchXIcon,
  SquareIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, EmptyState, TextArea } from '@linearbits/sdk/ui';
import { csvFileName } from '@erp/kit/csv';
import { sortRowsBy } from '@erp/kit/sort';
import { formatCount, formatMoney, formatQuantity } from '@erp/kit/format';
import { useErpCurrency, useErpSession } from '@erp/hooks/useErpSession';
import { useErpResource, type ErpResource } from '@erp-platform/api/useErpResource';
import { saveBlob } from '@erp-platform/api/attachments';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { CopyButton } from '@erp/components/CopyButton';
import { ErpStack } from '@erp/components/PageKit';
import { TrendChart } from '@erp/components/charts/TrendChart';
import { byteLength } from '../lib/assistant';
import {
  askForReport,
  barsOf,
  cellText,
  fetchReportAccess,
  MAX_REPORT_QUESTION_BYTES,
  reportCsv,
  reportError,
  rowCurrency,
  rerunReport,
  specFacts,
  starterReports,
  trendOf,
  type ReportAnswer,
  type ReportColumn,
  type ReportDataset,
  type ReportResult,
  type ReportRow,
} from '../lib/report';

const UNAVAILABLE = {
  not_configured: {
    title: 'Reports in words are not set up',
    hint: 'They are written with Claude. Whoever runs this server sets ANTHROPIC_API_KEY to turn them on.',
  },
  no_access: {
    title: 'Nothing you can report on',
    hint: 'A report is made from the records your role can open. Ask an admin for access to reports and to sales, finance or stock records.',
  },
} as const;

function download(report: ReportResult, title: string) {
  saveBlob(new Blob([reportCsv(report)], { type: 'text/csv;charset=utf-8' }), csvFileName(title));
}

function Bars({
  report,
  format,
}: {
  readonly report: ReportResult;
  readonly format: (column: ReportColumn, value: unknown) => string;
}) {
  const bars = barsOf(report);
  const measure = report.columns.find((column) => column.role === 'measure');
  if (!bars || !measure) return null;
  return (
    <ul
      aria-label={`${measure.title}, largest first`}
      className="m-0 flex list-none flex-col gap-1.5 p-0"
    >
      {bars.map((bar, index) => (
        <li
          key={`${bar.label}-${index}`}
          className="grid grid-cols-[minmax(0,12rem)_1fr_auto] items-center gap-2"
        >
          <span className={cn(chromeText.sm, 'truncate text-ink')}>{bar.label}</span>
          <span
            aria-hidden="true"
            className="h-2 rounded-sm bg-[color-mix(in_oklab,var(--text)_8%,transparent)]"
          >
            <span className="block h-2 rounded-sm bg-accent" style={{ width: `${bar.width}%` }} />
          </span>
          <span className={cn(chromeText.sm, 'erp-num text-ink')}>
            {format(measure, bar.value)}
          </span>
        </li>
      ))}
    </ul>
  );
}

function ReportView({
  answer,
  report,
  datasets,
  refreshing,
  onRefresh,
}: {
  readonly answer: ReportAnswer;
  readonly report: ReportResult;
  readonly datasets: readonly ReportDataset[];
  readonly refreshing: boolean;
  readonly onRefresh: () => void;
}) {
  const companyCurrency = useErpCurrency();
  const [query, setQuery] = useState('');
  const [sort, setSort] = useState<string | undefined>();
  // Amounts are in the records' own currency, which need not be the company's.
  const currency = rowCurrency(report, undefined, companyCurrency);
  const format = (column: ReportColumn, value: unknown, row?: ReportRow) =>
    cellText(column, value, rowCurrency(report, row, companyCurrency));
  const title = answer.title || report.title;
  const titles = Object.fromEntries(
    (datasets.find((dataset) => dataset.key === report.dataset)?.fields ?? []).map((field) => [
      field.name,
      field.title,
    ]),
  );
  const facts = specFacts(report, titles);
  const trend = trendOf(report);
  const measure = report.columns.find((column) => column.role === 'measure');
  const axis = (value: number) =>
    measure?.kind === 'money' ? formatMoney(value, currency, true) : formatQuantity(value);

  const term = query.trim().toLowerCase();
  const matches = term
    ? report.rows.filter((row) =>
        report.columns.some((column) =>
          format(column, row[column.key], row).toLowerCase().includes(term),
        ),
      )
    : report.rows;
  const rows = sortRowsBy(matches, sort, (row, key) => {
    const value = row[key];
    if (value === null || value === undefined || value === '') return null;
    const column = report.columns.find((field) => field.key === key);
    if (column?.kind === 'money' || column?.kind === 'number') return Number(value);
    return String(value);
  });
  const visible = { ...report, rows };
  const columns: readonly DataTableColumn<ReportRow>[] = report.columns.map((column) => ({
    key: column.key,
    header: column.title,
    sortable: true,
    align: column.kind === 'money' || column.kind === 'number' ? 'right' : 'left',
    render: (row) => (
      <span className={column.role === 'measure' ? 'erp-num text-ink' : undefined}>
        {format(column, row[column.key], row)}
      </span>
    ),
  }));
  const totals = report.totals;
  const measures = report.columns.filter((column) => column.role === 'measure');

  return (
    <ErpPanel padded title={title} collapsible={false}>
      <div className="flex flex-col gap-3">
        <p className="m-0 text-ink">{answer.summary}</p>
        <ul
          aria-label="What this report covers"
          className="m-0 flex list-none flex-wrap items-center gap-1.5 p-0"
        >
          <li>
            <Chip tone="muted" icon={null}>
              {report.title}
            </Chip>
          </li>
          {facts.map((fact) => (
            <li key={fact}>
              <Chip tone="muted" icon={null}>
                {fact}
              </Chip>
            </li>
          ))}
        </ul>
        {(report.notes ?? []).map((note) => (
          <p key={note} className={cn(chromeText.sm, 'm-0 text-warn')}>
            {note}
          </p>
        ))}
        {trend && measure && (
          <TrendChart
            points={trend}
            title={title}
            description={`${measure.title} for each period, ${trend[0]?.label ?? ''} to ${trend[trend.length - 1]?.label ?? ''}.`}
            valueLabel={measure.title}
            formatValue={(value) => format(measure, value)}
            formatAxis={axis}
          />
        )}
        {!trend && <Bars report={report} format={format} />}
        {report.rows.length > 0 && (
          <div className="flex flex-wrap items-center gap-2">
            <SearchField
              label="Search report rows"
              placeholder="Search returned rows"
              value={query}
              onChange={setQuery}
              onClear={() => setQuery('')}
              className="w-56 max-w-full"
            />
            {term && (
              <span role="status" className={cn(chromeText.sm, 'text-ink3')}>
                {formatCount(rows.length)} of {formatCount(report.rows.length)} rows shown
              </span>
            )}
            {sort && (
              <Btn size="xs" variant="quiet" onClick={() => setSort(undefined)}>
                Original order
              </Btn>
            )}
          </div>
        )}
        <DataTable
          label={`Rows: ${title}`}
          columns={columns}
          rows={rows}
          sort={sort}
          onSort={(next) => setSort(next ?? undefined)}
          rowKey={(_, index) => String(index)}
          empty={
            term && report.rows.length
              ? {
                  icon: <SearchXIcon />,
                  title: 'No matching rows',
                  action: (
                    <Btn variant="quiet" onClick={() => setQuery('')}>
                      Clear search
                    </Btn>
                  ),
                }
              : {
                  icon: <SearchXIcon />,
                  title: 'No records match',
                  hint: 'Nothing fits the period and filters above. Ask for a wider period or fewer filters.',
                }
          }
        />
        {totals && measures.length > 0 && (
          <p className={cn(chromeText.sm, 'm-0 text-ink')}>
            Over every matching record:{' '}
            {measures
              .map((column) => `${column.title} ${format(column, totals[column.key])}`)
              .join(' · ')}
          </p>
        )}
        {report.truncated && (
          <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
            Showing the first {formatCount(report.rows.length)} rows; more match.
            {totals ? ' The line above counts them all.' : ''}
          </p>
        )}
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            The figures are read from your records as your role sees them. Days and periods follow
            the company calendar ({report.time_zone}).
          </p>
          <div className="flex flex-wrap gap-2">
            <Btn icon={<RefreshCwIcon />} onClick={onRefresh} disabled={refreshing}>
              {refreshing ? 'Refreshing…' : 'Refresh figures'}
            </Btn>
            {rows.length > 0 && (
              <CopyButton value={reportCsv(visible, true)} label="Copy rows for spreadsheet" />
            )}
            <Btn
              icon={<DownloadIcon />}
              onClick={() => download(visible, title)}
              disabled={rows.length === 0}
            >
              Download CSV
            </Btn>
          </div>
        </div>
      </div>
    </ErpPanel>
  );
}

/**
 * Reports described in words (`POST /api/v1/ai/report`). Claude writes the
 * report's specification from the question; the ERP checks it and runs it as
 * the signed-in person, so every figure comes from the database. A report can
 * be changed with a follow-up, refreshed without the model, and downloaded.
 * Nothing is saved: leaving the page forgets the report.
 */
export default function ReportPage() {
  const access = useErpResource('ai:report-access', fetchReportAccess);
  const session = useErpSession();
  const epoch = session.status === 'ready' ? session.epoch : null;
  return <ReportSession key={JSON.stringify([epoch, access.data?.reason])} access={access} />;
}

function ReportSession({
  access,
}: {
  readonly access: ErpResource<Awaited<ReturnType<typeof fetchReportAccess>>>;
}) {
  const [draft, setDraft] = useState('');
  const [asked, setAsked] = useState('');
  const [answer, setAnswer] = useState<ReportAnswer | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pending, setPending] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const inFlight = useRef<AbortController | null>(null);
  const refreshInFlight = useRef<AbortController | null>(null);
  const answerRef = useRef<ReportAnswer | null>(null);

  useEffect(
    () => () => {
      inFlight.current?.abort();
      refreshInFlight.current?.abort();
    },
    [],
  );
  useEffect(() => {
    answerRef.current = answer;
  }, [answer]);

  const report = answer?.report ?? null;
  const tooLong = byteLength(draft) > MAX_REPORT_QUESTION_BYTES;
  const canAsk = draft.trim() !== '' && !tooLong && !pending;

  const ask = async (text: string, change: boolean) => {
    const question = text.trim();
    if (!question || pending || byteLength(question) > MAX_REPORT_QUESTION_BYTES) return;
    refreshInFlight.current?.abort();
    refreshInFlight.current = null;
    setRefreshing(false);
    const controller = new AbortController();
    inFlight.current?.abort();
    inFlight.current = controller;
    setPending(true);
    setError(null);
    setAsked(question);
    setDraft('');
    try {
      const made = await askForReport(
        question,
        change ? report?.spec : undefined,
        controller.signal,
      );
      if (controller.signal.aborted) {
        setDraft((current) => current || question);
        return;
      }
      // A change that gave no report leaves the one on screen in place.
      setAnswer((shown) =>
        made.report || !change || !shown ? made : { ...shown, summary: made.summary },
      );
    } catch (failure) {
      if (controller.signal.aborted) setDraft((current) => current || question);
      else setError(reportError(failure));
    } finally {
      if (inFlight.current === controller) {
        inFlight.current = null;
        setPending(false);
      }
    }
  };

  const refresh = async () => {
    if (!report || refreshing || pending) return;
    const refreshed = report;
    // A report made while the figures were being read again replaces this one:
    // the fresh figures of the old report must not land under the new title.
    const stillShown = () => answerRef.current?.report === refreshed;
    const controller = new AbortController();
    refreshInFlight.current?.abort();
    refreshInFlight.current = controller;
    setRefreshing(true);
    setError(null);
    try {
      const fresh = await rerunReport(refreshed.spec, controller.signal);
      if (controller.signal.aborted) return;
      setAnswer((shown) =>
        shown && shown.report === refreshed ? { ...shown, report: fresh } : shown,
      );
    } catch (failure) {
      if (!controller.signal.aborted && stillShown()) setError(reportError(failure));
    } finally {
      if (refreshInFlight.current === controller) {
        refreshInFlight.current = null;
        setRefreshing(false);
      }
    }
  };

  const stop = () => inFlight.current?.abort();
  const onSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    void ask(draft, report !== null);
  };
  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing) return;
    event.preventDefault();
    void ask(draft, report !== null);
  };

  const info = access.data;
  const unavailable = info?.reason ? UNAVAILABLE[info.reason] : undefined;
  const starters = info && !info.reason ? starterReports(info.datasets) : [];

  return (
    <ErpPage
      size="large"
      icon={FileBarChartIcon}
      eyebrow="Assistant"
      title="Reports in words"
      description="Describe the report you want. It is built from your records."
    >
      <ErpStack>
        {access.error !== null && !info && (
          <LoadFailed
            title="Could not check what you can report on"
            error={access.error}
            onRetry={access.reload}
          />
        )}
        {access.loading && !info && (
          <p role="status" className={cn(chromeText.sm, 'm-0 text-ink3')}>
            Checking what you can report on…
          </p>
        )}
        {info && unavailable && (
          <EmptyState
            icon={info.reason === 'no_access' ? <LockIcon /> : <KeyRoundIcon />}
            title={unavailable.title}
            hint={unavailable.hint}
          />
        )}
        {info && !info.reason && (
          <>
            <ErpPanel padded collapsible={false}>
              <form onSubmit={onSubmit} className="flex flex-col gap-2">
                <TextArea
                  aria-label={
                    report ? 'Change this report, or describe another' : 'Describe the report'
                  }
                  aria-invalid={tooLong || undefined}
                  rows={2}
                  placeholder={
                    report
                      ? 'Change it: "by quarter instead", "only cash sales", "top 10"'
                      : 'Sales by month this year'
                  }
                  value={draft}
                  onChange={(event) => setDraft(event.target.value)}
                  onKeyDown={onKeyDown}
                />
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <p className={cn(chromeText.xs, 'm-0', tooLong ? 'text-bad' : 'text-ink3')}>
                    {tooLong
                      ? 'That is too long. Shorten it to send it.'
                      : `You can report on: ${info.datasets.map((dataset) => dataset.title).join(', ')}.`}
                  </p>
                  <div className="flex flex-wrap gap-2">
                    {report && (
                      <Btn disabled={!canAsk} onClick={() => void ask(draft, false)}>
                        New report
                      </Btn>
                    )}
                    <Btn
                      type="submit"
                      variant="primary"
                      icon={<CornerDownLeftIcon />}
                      disabled={!canAsk}
                    >
                      {report ? 'Change report' : 'Make report'}
                    </Btn>
                  </div>
                </div>
              </form>
              {!answer && !pending && starters.length > 0 && (
                <div className="mt-3 flex flex-wrap gap-2">
                  {starters.map((question) => (
                    <Btn key={question} onClick={() => void ask(question, false)}>
                      {question}
                    </Btn>
                  ))}
                </div>
              )}
            </ErpPanel>
            {pending && (
              <div className="flex flex-wrap items-center gap-2">
                <p role="status" className={cn(chromeText.sm, 'm-0 text-ink3')}>
                  Making the report for “{asked}”…
                </p>
                <Btn icon={<SquareIcon />} onClick={stop}>
                  Stop
                </Btn>
              </div>
            )}
            {error && (
              <p role="alert" className={cn(chromeText.sm, 'm-0 text-bad')}>
                {error}
              </p>
            )}
            {answer && report && (
              <ReportView
                key={JSON.stringify(report.spec)}
                answer={answer}
                report={report}
                datasets={info.datasets}
                refreshing={refreshing}
                onRefresh={() => void refresh()}
              />
            )}
            {answer && !report && !pending && (
              <ErpPanel padded title="No report for that" collapsible={false}>
                <p className="m-0 whitespace-pre-wrap text-ink">{answer.summary}</p>
              </ErpPanel>
            )}
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}
