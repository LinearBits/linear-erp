import { useState } from 'react';
import { Link } from 'react-router-dom';
import {
  CircleCheckIcon,
  HashIcon,
  PenLineIcon,
  ScanSearchIcon,
  ShieldAlertIcon,
} from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayLongLabel } from '@erp/kit/days';
import { formatCount, formatMoney } from '@erp/kit/format';
import { useErpCurrency } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useReviewResource } from '@erp/components/useReviewResource';
import { ReviewQueue } from '@erp/components/ReviewQueue';
import { ButtonLink } from '@erp/components/ButtonLink';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage, ErpPanel } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { Sheet } from '@erp/components/Sheet';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import {
  conformityCopy,
  digitList,
  digitsThatStandOut,
  fetchLedgerReview,
  journalName,
  kindCounts,
  kindLabel,
  REVIEW_WINDOWS,
  reviewWindowLabel,
  severityCopy,
  type AnomalyReason,
  type DigitShare,
  type LedgerFlag,
  type ReviewWindow,
} from '../lib/ledgerReview';
import { accountLedgerPath, financePath, journalPath } from '../lib/links';

const VIEWS = ['review', 'table'] as const;
const flagKey = (flag: LedgerFlag) => flag.journal_id;
const digitKey = (digit: DigitShare) => String(digit.digit);
const percent = (value: number) => `${value.toFixed(1)}%`;

const DIGIT_COLUMNS: readonly DataTableColumn<DigitShare>[] = [
  {
    key: 'digit',
    header: 'First digit',
    render: (digit) => <span className="erp-num">{digit.digit}</span>,
  },
  {
    key: 'count',
    header: 'Amounts',
    align: 'right',
    render: (digit) => <span className="erp-num">{formatCount(digit.count)}</span>,
  },
  {
    key: 'share',
    header: 'Share',
    align: 'right',
    render: (digit) => <span className="erp-num">{percent(digit.share)}</span>,
  },
  {
    key: 'expected',
    header: 'Expected',
    align: 'right',
    render: (digit) => <span className="erp-num text-ink3">{percent(digit.expected)}</span>,
  },
  {
    key: 'difference',
    header: 'Difference',
    align: 'right',
    render: (digit) => {
      const difference = digit.share - digit.expected;
      return (
        <span className={cn('erp-num', difference >= 2 ? 'font-semibold text-warn' : 'text-ink3')}>
          {difference > 0 ? '+' : difference < 0 ? '−' : ''}
          {percent(Math.abs(difference))}
        </span>
      );
    },
  },
];

/**
 * The ledger review (`getLedgerAnomalies`): posted journals worth a second
 * look (posted twice, far above what an account usually takes, entered long
 * after their date, accounts never used together), the most pressing first,
 * and the first digits of the window's amounts against Benford's law. Nothing
 * is changed from here; a journal listed is a question, not an error.
 */
export default function LedgerReviewPage() {
  const currency = useErpCurrency();
  const [days, setDays] = useScreenPref<ReviewWindow>('reviewWindow', '90', {
    allowed: REVIEW_WINDOWS,
  });
  const [layout, setLayout] = useQueryParam<(typeof VIEWS)[number]>('view', 'review', {
    allowed: VIEWS,
  });
  const [selected, setSelected] = useState<string | null>(null);
  const [open, setOpen] = useState<string | null>(null);
  const resource = useReviewResource(`entity:JournalEntry:review:${days}`, (signal) =>
    fetchLedgerReview(Number(days), signal),
  );
  const review = resource.data;
  const summary = review?.summary;
  const openFlag = review?.flags.find((flag) => flag.journal_id === open);
  const selectedIndex = Math.max(
    0,
    review?.flags.findIndex((flag) => flag.journal_id === selected) ?? -1,
  );
  const activeId = review?.flags[selectedIndex]?.journal_id;
  const money = (value: number) => formatMoney(value, currency);
  const digits = conformityCopy(review?.benford ?? null);
  const standOut = digitsThatStandOut(review?.benford ?? null);

  const columns: readonly DataTableColumn<LedgerFlag>[] = [
    {
      key: 'journal',
      header: 'Journal',
      render: (flag) => (
        <span className="flex min-w-0 flex-col">
          <span className="truncate text-ink">{journalName(flag)}</span>
          <span className={cn(chromeText.xs, 'truncate text-ink3')}>
            {[flag.date ? dayLongLabel(flag.date) : '', flag.description]
              .filter(Boolean)
              .join(' · ')}
          </span>
        </span>
      ),
    },
    {
      key: 'severity',
      header: 'Review',
      render: (flag) => {
        const copy = severityCopy(flag.severity);
        return (
          <Chip tone={copy.tone} icon={null}>
            {copy.label}
          </Chip>
        );
      },
    },
    {
      key: 'reasons',
      header: 'Why',
      render: (flag) => (
        <span className="inline-flex flex-wrap gap-1">
          {flag.reasons.map((reason) => (
            <Chip key={reason.kind} tone="muted" icon={null}>
              {kindLabel(reason.kind)}
            </Chip>
          ))}
        </span>
      ),
    },
    {
      key: 'source',
      header: 'Entered',
      render: (flag) => (
        <span className={cn(chromeText.sm, 'text-ink3')}>
          {flag.manual ? 'By hand' : 'By the system'}
        </span>
      ),
    },
    {
      key: 'amount',
      header: 'Amount',
      align: 'right',
      render: (flag) => <span className="erp-num">{money(flag.amount)}</span>,
    },
  ];

  const accountLink = (id: string | undefined, name: string | undefined) =>
    id ? (
      <Link
        to={accountLedgerPath(id, review?.from, review?.as_of)}
        className={cn('text-accent underline-offset-2 hover:underline', focusRing)}
      >
        {name || 'An account that was deleted since'}
      </Link>
    ) : null;

  const reasonNote = (reason: AnomalyReason) => {
    if (reason.kind === 'unusual_amount' && reason.amount && reason.typical)
      return `${money(reason.amount)} against a usual ${money(reason.typical)}.`;
    return '';
  };

  const details = (flag: LedgerFlag) => (
    <div className="flex flex-col gap-3">
      {flag.description && <p className={cn(chromeText.sm, 'm-0 text-ink3')}>{flag.description}</p>}
      <ul
        className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge p-0"
        aria-label="Why it is listed"
      >
        {flag.reasons.map((reason) => (
          <li key={reason.kind} className="flex flex-col gap-1.5 p-3">
            <span className="inline-flex flex-wrap items-center gap-1.5">
              <Chip tone={severityCopy(reason.severity).tone} icon={null}>
                {kindLabel(reason.kind)}
              </Chip>
            </span>
            <span className={cn(chromeText.sm, 'text-ink')}>
              {reason.detail} {reason.kind === 'unusual_amount' ? reasonNote(reason) : ''}
            </span>
            {reason.account_id && (
              <span className={cn(chromeText.sm, 'text-ink3')}>
                {accountLink(reason.account_id, reason.account_name)}
                {reason.other_account_id && (
                  <> and {accountLink(reason.other_account_id, reason.other_account_name)}</>
                )}
              </span>
            )}
            {reason.twin_id && (
              <Link
                to={journalPath(reason.twin_id)}
                className={cn(
                  chromeText.sm,
                  'text-accent underline-offset-2 hover:underline',
                  focusRing,
                )}
              >
                Open the other journal
              </Link>
            )}
          </li>
        ))}
      </ul>
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
        {flag.manual ? 'Entered by hand' : 'Written by the system'}
        {flag.posted ? ` on ${dayLongLabel(flag.posted)}` : ''}.
      </p>
      <ButtonLink variant="quiet" to={journalPath(flag.journal_id)}>
        Open the journal
      </ButtonLink>
    </div>
  );

  return (
    <ErpPage
      icon={ScanSearchIcon}
      eyebrow="Finance"
      title="Ledger review"
      description="Posted journals worth a second look before the books are closed."
      actions={
        <>
          <ButtonLink size="sm" variant="quiet" to={financePath('journals')}>
            Journals
          </ButtonLink>
          <RefreshButton loading={resource.loading} onClick={resource.reload} />
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Window"
          end={
            review?.flags.length ? (
              <Segments<(typeof VIEWS)[number]>
                label="Journal layout"
                value={layout}
                options={[
                  { value: 'review', label: 'Review' },
                  { value: 'table', label: 'Table' },
                ]}
                onChange={(next) => setLayout(next, { push: true })}
              />
            ) : undefined
          }
          start={
            <Segments
              label="Look back over"
              value={days}
              onChange={setDays}
              options={REVIEW_WINDOWS.map((value) => ({
                value,
                label: reviewWindowLabel(value),
              }))}
            />
          }
        />
        {resource.error !== null && !review && (
          <LoadFailed
            title="Could not review the ledger"
            error={resource.error}
            onRetry={resource.reload}
          />
        )}
        {resource.error !== null && review && (
          <p role="alert" className={cn(chromeText.sm, 'm-0 text-warn')}>
            Could not refresh ({resource.error}). These are the figures from before.
          </p>
        )}
        {review?.incomplete && (
          <p className={cn(chromeText.sm, 'm-0 text-warn')}>
            The ledger holds more than one review reads: part of this window, or of the year before
            it that amounts are held against, was left out. Choose a shorter window.
          </p>
        )}
        {(review || resource.loading) && (
          <KpiRow label="Review summary">
            {summary ? (
              <>
                <StatTile
                  label="To look at"
                  value={formatCount(summary.flagged)}
                  hint={
                    kindCounts(summary.by_kind)
                      .map((entry) => `${entry.count} ${kindLabel(entry.kind).toLowerCase()}`)
                      .join(' · ') || 'Nothing stands out'
                  }
                  tone={summary.flagged ? 'warn' : 'good'}
                  icon={ShieldAlertIcon}
                />
                <StatTile
                  label="Journals read"
                  value={formatCount(summary.journals)}
                  hint={review ? `Since ${dayLongLabel(review.from)}` : undefined}
                  icon={ScanSearchIcon}
                />
                <StatTile
                  label="Entered by hand"
                  value={formatCount(summary.manual)}
                  hint="The rest were written by sales, bills and runs"
                  icon={PenLineIcon}
                />
                <StatTile
                  label="First digits"
                  value={digits.label}
                  hint={digits.hint}
                  tone={digits.tone === 'bad' ? 'bad' : digits.tone === 'warn' ? 'warn' : 'neutral'}
                  icon={HashIcon}
                />
              </>
            ) : (
              <>
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
                <StatTileSkeleton />
              </>
            )}
          </KpiRow>
        )}
        {review && (
          <ErpPanel title="Journals to look at" collapsible={false}>
            {layout === 'review' && review.flags.length > 0 ? (
              <ReviewQueue
                label="Flagged journals"
                items={review.flags}
                itemKey={flagKey}
                activeIndex={selectedIndex}
                onSelect={(index) => setSelected(review.flags[index]?.journal_id ?? null)}
                summary={(flag) => ({
                  title: journalName(flag),
                  subtitle: [
                    severityCopy(flag.severity).label,
                    ...flag.reasons.map((reason) => kindLabel(reason.kind)),
                  ].join(' · '),
                  meta: money(flag.amount),
                  tone:
                    flag.severity === 'high'
                      ? 'bad'
                      : flag.severity === 'medium'
                        ? 'warn'
                        : 'neutral',
                })}
              >
                {(flag) => (
                  <>
                    <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                      <h3 className="font-semibold text-ink">{journalName(flag)}</h3>
                      <span className={cn(chromeText.sm, 'text-ink2 tabular-nums')}>
                        {[flag.date && dayLongLabel(flag.date), money(flag.amount)]
                          .filter(Boolean)
                          .join(' · ')}
                      </span>
                    </div>
                    {details(flag)}
                  </>
                )}
              </ReviewQueue>
            ) : (
              <DataTable
                label="Journals to look at, the most pressing first"
                columns={columns}
                rows={review.flags}
                rowKey={flagKey}
                onRowActivate={(flag) => {
                  setSelected(flag.journal_id);
                  setOpen(flag.journal_id);
                }}
                activeKey={open ?? (selected ? activeId : undefined)}
                empty={{
                  icon: <CircleCheckIcon />,
                  title: 'Nothing stands out',
                  hint: 'No journal of this window was posted twice, far out of line, or out of its time.',
                }}
              />
            )}
            <p className={cn(chromeText.sm, 'mt-2 mb-0 text-ink3')}>
              {review.truncated ? 'Showing the journals that most need a look. ' : ''}A journal here
              may need a closer look. Amounts are compared with the same account during the year
              before this window.
            </p>
          </ErpPanel>
        )}
        {review?.benford && (
          <ErpPanel padded title="First digits of the amounts">
            <p className={cn(chromeText.sm, 'mt-0 mb-2 text-ink3')}>
              Amounts that grow out of ordinary trade lead with 1 about three times in ten and with
              9 about once in twenty (Benford’s law). Amounts made up, or kept under a limit, tend
              not to.{' '}
              {standOut.length > 0
                ? `Here ${digitList(standOut)} ${standOut.length === 1 ? 'leads' : 'lead'} more often than expected.`
                : 'Here no digit leads much more often than expected.'}
            </p>
            <DataTable
              label="First digits against Benford’s law"
              columns={DIGIT_COLUMNS}
              rows={review.benford.digits}
              rowKey={digitKey}
              empty={{ icon: <HashIcon />, title: 'No amounts' }}
            />
          </ErpPanel>
        )}
      </ErpStack>
      <Sheet
        open={openFlag !== undefined}
        onClose={() => setOpen(null)}
        title={openFlag ? journalName(openFlag) : ''}
        subtitle={
          openFlag
            ? [openFlag.date ? dayLongLabel(openFlag.date) : '', money(openFlag.amount)]
                .filter(Boolean)
                .join(' · ')
            : undefined
        }
      >
        {openFlag && details(openFlag)}
      </Sheet>
    </ErpPage>
  );
}
