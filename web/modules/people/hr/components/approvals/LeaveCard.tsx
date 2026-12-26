import { Link } from 'react-router-dom';
import { CheckIcon, UsersIcon, XIcon } from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, Meter } from '@linearbits/sdk/ui';
import { dayRangeLabel } from '@erp/kit/days';
import { formatCount, formatQuantity } from '@erp/kit/format';
import { plural } from '@/lib/utils/plural';
import { profileLink } from '../../lib/links';
import { balanceFit, type ReviewDetails } from '../../lib/leaveApprovals';
import type { LeaveRow } from '../../lib/people';

export type DecisionColumn = 'pending' | 'approved' | 'rejected';

/** One year's balance against the request: a bar of what it takes, and what is left after. */
function BalanceLine({
  year,
  requested,
  available,
  showYear,
}: {
  readonly year: number;
  readonly requested: number;
  readonly available: number | null;
  readonly showYear: boolean;
}) {
  if (available === null) {
    return (
      <p className={cn(chromeText.xs, 'text-ink3')}>
        {`${showYear ? `${year}: ` : ''}${formatQuantity(requested)} ${plural(requested, 'day')} · this type has no balance`}
      </p>
    );
  }
  const fit = balanceFit(requested, available);
  return (
    <div className="flex flex-col gap-0.5">
      <Meter
        value={fit.share}
        max={1}
        height={4}
        tone={fit.short ? 'bad' : fit.share > 0.75 ? 'warn' : 'accent'}
        label={`${formatQuantity(requested)} of ${formatQuantity(available)} available ${plural(available, 'day')}`}
      />
      <p
        className={cn(
          chromeText.xs,
          'tabular-nums',
          fit.short ? 'font-medium text-bad' : 'text-ink3',
        )}
      >
        {`${showYear ? `${year}: ` : ''}${formatQuantity(available)} available · `}
        {fit.short
          ? `short by ${formatQuantity(-fit.after)}`
          : `${formatQuantity(fit.after)} left after`}
      </p>
    </div>
  );
}

/** A request's card on the approvals board; `showDetails` off keeps only who, what and when. */
export function LeaveCard({
  row,
  column,
  name,
  type,
  reason,
  details,
  away,
  awayNames,
  peak,
  fallbackLeft,
  year,
  showYear,
  decidable,
  busy,
  showDetails,
  onApprove,
  onReject,
}: {
  readonly row: LeaveRow;
  readonly column: DecisionColumn;
  readonly name: string;
  readonly type: string;
  readonly reason: string | undefined;
  readonly details: ReviewDetails | undefined;
  /** How many others are on approved leave during it. */
  readonly away: number;
  /** Their names as one sentence ("Ana, Bo, and Cy"), shown on hover. */
  readonly awayNames: string;
  /** The most of them away on one day. */
  readonly peak: number;
  /** The stored balance of `year`, for requests without review details. */
  readonly fallbackLeft: number | undefined;
  /** The year the leave starts in. */
  readonly year: number;
  /** Names `year` beside the stored balance: it is not the current year's. */
  readonly showYear: boolean;
  readonly decidable: boolean;
  readonly busy: boolean;
  readonly showDetails: boolean;
  readonly onApprove: () => void;
  readonly onReject: () => void;
}) {
  const years = details?.years ?? [];
  const pending = column === 'pending';
  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex min-w-0 items-start gap-2">
        <div className="min-w-0 flex-1">
          <Link
            to={profileLink(row.employeeId)}
            className={cn(
              chromeText.sm,
              focusRing,
              'block truncate rounded font-semibold text-ink hover:underline',
            )}
          >
            {name}
          </Link>
          <p className={cn(chromeText.xs, 'truncate text-ink3')}>
            {`${type} · ${dayRangeLabel(row.start, row.end)}`}
          </p>
        </div>
        <Chip tone={pending ? 'warn' : column === 'approved' ? 'good' : 'bad'} icon={null} mono>
          {`${formatQuantity(row.days)}d`}
        </Chip>
      </div>
      {showDetails && reason && (
        <p className={cn(chromeText.xs, 'line-clamp-2 text-ink2')}>{reason}</p>
      )}
      {showDetails &&
        pending &&
        (years.length ? (
          years.map((y) => (
            <BalanceLine
              key={y.year}
              year={y.year}
              requested={y.days}
              available={y.available}
              showYear={years.length > 1}
            />
          ))
        ) : fallbackLeft !== undefined ? (
          <BalanceLine
            year={year}
            requested={row.days}
            available={fallbackLeft}
            showYear={showYear}
          />
        ) : null)}
      {pending && (
        <div className="flex flex-wrap items-center gap-1">
          {showDetails && away > 0 && (
            <span
              title={awayNames}
              className={cn(chromeText.xs, 'inline-flex items-center gap-1 text-ink3')}
            >
              <UsersIcon aria-hidden="true" className="size-3" />
              {`${formatCount(away)} away then${peak > 1 ? ` (up to ${formatCount(peak)} a day)` : ''}`}
            </span>
          )}
          {details?.decision === 'workflow' && (
            <Chip tone="accent" icon={null}>
              Approval chain
            </Chip>
          )}
          {details && details.decision === 'none' && (
            <Chip tone="muted" icon={null}>
              Not yours to decide
            </Chip>
          )}
        </div>
      )}
      {pending && details?.decision === 'none' && details.note && (
        <p className={cn(chromeText.xs, 'text-ink3')}>{details.note}</p>
      )}
      {decidable && (
        <div className="flex gap-1">
          <Btn
            size="xs"
            variant="good"
            icon={<CheckIcon className="size-3" />}
            disabled={busy}
            onClick={onApprove}
            aria-label={`Approve ${name}’s leave`}
          >
            Approve
          </Btn>
          <Btn
            size="xs"
            variant="quiet"
            icon={<XIcon className="size-3" />}
            disabled={busy}
            onClick={onReject}
            aria-label={`Reject ${name}’s leave`}
          >
            Reject
          </Btn>
        </div>
      )}
    </div>
  );
}
