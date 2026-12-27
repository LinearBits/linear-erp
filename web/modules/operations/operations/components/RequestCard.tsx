import { useEffect, useRef, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { ArrowUpRightIcon, CheckIcon, XIcon } from 'lucide-react';
import { hueForName } from '@linearbits/sdk';
import { Btn, Chip, chromeText, cn, focusRing, TextInput } from '@linearbits/sdk/ui';
import { formatDateTime } from '@erp/kit/format';
import { Timestamp } from '@erp/components/Timestamp';
import { recordPath, requestLabel } from '../lib/approvalChain';
import type { InboxRequest } from '../lib/approvalInbox';
import { ChainProgress } from './ChainProgress';
import { RequestSourceNote } from './RequestSourceNote';

type ChipTone = 'good' | 'bad' | 'warn' | 'muted';

const STATUS_CHIP: Readonly<Record<string, { label: string; tone: ChipTone }>> = {
  pending: { label: 'Waiting', tone: 'warn' },
  approved: { label: 'Approved', tone: 'good' },
  rejected: { label: 'Rejected', tone: 'bad' },
  cancelled: { label: 'Withdrawn', tone: 'muted' },
};
const WAITING_CHIP = { label: 'Waiting', tone: 'warn' } as const;

/**
 * One approval request: what is asked, its chain's progress, the latest
 * reason given, and (for a decider) approve or reject in place. `compact`
 * keeps each stage to its name; the `active` card's controls carry the page's
 * a / r / o keys.
 */
export function RequestCard({
  request,
  now,
  active,
  compact,
  review = false,
  canDecide,
  forSomebodyElse,
  decidesFor,
  rejecting,
  reason,
  setReason,
  busy,
  deciding,
  onFocus,
  onApprove,
  onReject,
  onStartReject,
  onCancelReject,
}: {
  readonly request: InboxRequest;
  readonly now: Date;
  readonly active: boolean;
  readonly compact: boolean;
  readonly review?: boolean;
  readonly canDecide: boolean;
  /** The viewer decides requests, but sent this one or approved this stage of it. */
  readonly forSomebodyElse: boolean;
  /** Whom the viewer would decide it for, by name, when they stand in. */
  readonly decidesFor?: string | undefined;
  readonly rejecting: boolean;
  readonly reason: string;
  readonly setReason: (value: string) => void;
  readonly busy: boolean;
  /** This card's decision is being sent. */
  readonly deciding: boolean;
  readonly onFocus: () => void;
  readonly onApprove: () => void;
  readonly onReject: (reason: string) => void;
  readonly onStartReject: () => void;
  readonly onCancelReject: () => void;
}) {
  const ref = useRef<HTMLLIElement>(null);
  useEffect(() => {
    if (active && !review) ref.current?.scrollIntoView({ block: 'nearest' });
  }, [active, review]);
  const link = recordPath(request.type, request.recordId);
  const label = requestLabel(request.type);
  const chip = STATUS_CHIP[request.status] ?? WAITING_CHIP;
  const lastReason = request.progress?.decisions.filter((d) => d.reason).at(-1);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (reason.trim()) onReject(reason.trim());
  };
  return (
    <li
      ref={ref}
      tabIndex={-1}
      onFocus={onFocus}
      aria-current={active || undefined}
      className={cn(
        'flex scroll-mt-[var(--erp-sticky-offset,0px)] flex-col outline-none',
        !review && 'rounded-[var(--radius)] border bg-panel',
        review
          ? 'gap-4'
          : compact
            ? 'gap-1.5 px-[var(--erp-panel-pad,0.75rem)] py-2'
            : 'gap-2 p-[var(--erp-panel-pad,0.75rem)]',
        !review &&
          (active ? 'border-[var(--eh-line)] ring-1 ring-[var(--eh-line)]' : 'border-edge'),
      )}
    >
      <div className="flex flex-wrap items-center gap-2">
        <span
          aria-hidden="true"
          data-erp-hue={hueForName(request.type || 'request')}
          className={cn(
            'erp-chip erp-chip--solid text-xs font-semibold',
            compact ? 'size-6' : 'size-7',
          )}
        >
          {label.slice(0, 1)}
        </span>
        <span className="min-w-0 flex-1">
          <span className={cn(chromeText.sm, 'block truncate font-semibold text-ink')}>
            {label}
            {request.reference && <span className="text-ink2">{` · ${request.reference}`}</span>}
            {request.progress?.byChain && (
              <span className="font-normal text-ink3">{` · ${request.progress.chainName}`}</span>
            )}
          </span>
          {formatDateTime(request.createdAt) && (
            <span className={cn(chromeText.xs, 'block text-ink3')}>
              Asked <Timestamp value={request.createdAt} show="relative" />
            </span>
          )}
        </span>
        <Chip tone={chip.tone} icon={null}>
          {chip.label}
        </Chip>
        {link && (
          <Link
            to={link}
            aria-keyshortcuts={active ? 'o' : undefined}
            className={cn(
              focusRing,
              chromeText.xs,
              'inline-flex items-center gap-0.5 font-medium text-[var(--eh-ink)] hover:underline',
            )}
          >
            Open the record{' '}
            <ArrowUpRightIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
          </Link>
        )}
      </div>
      {request.message && (
        <p className={cn(chromeText.sm, 'm-0 break-words text-ink')}>{request.message}</p>
      )}
      {request.progress && (
        <ChainProgress progress={request.progress} now={now} compact={compact} />
      )}
      {request.source && <RequestSourceNote source={request.source} />}
      {lastReason && (
        <p className={cn(chromeText.xs, 'text-ink2')}>
          <span className="text-ink3">{`Stage ${lastReason.stage} said: `}</span>
          {lastReason.reason}
        </p>
      )}
      {forSomebodyElse && request.status === 'pending' && (
        <p className={cn(chromeText.xs, 'text-ink2')}>
          You sent this or already approved it, so somebody else has to decide.
        </p>
      )}
      {canDecide && request.status === 'pending' && request.decidesFor && (
        <p className={cn(chromeText.xs, 'text-ink2')}>
          {`You decide this for ${decidesFor ?? 'an absent approver'}.`}
        </p>
      )}
      {canDecide &&
        request.status === 'pending' &&
        (rejecting ? (
          <form onSubmit={submit} data-print="hide" className="flex flex-wrap items-center gap-2">
            <TextInput
              autoFocus
              aria-label="Why is it rejected?"
              aria-required="true"
              placeholder="Why is it rejected? (the requester sees this)"
              value={reason}
              onChange={(e) => setReason(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Escape') {
                  e.preventDefault();
                  onCancelReject();
                }
              }}
              className="min-w-[14rem] flex-1"
            />
            <Btn
              type="submit"
              size="sm"
              variant="danger"
              loading={deciding}
              disabled={!deciding && (busy || !reason.trim())}
            >
              Reject
            </Btn>
            <Btn size="sm" variant="quiet" disabled={busy} onClick={onCancelReject}>
              Cancel
            </Btn>
          </form>
        ) : (
          <div data-print="hide" className="flex flex-wrap items-center gap-2">
            <Btn
              size="sm"
              variant="primary"
              loading={deciding}
              disabled={busy && !deciding}
              icon={<CheckIcon className="size-3.5" />}
              onClick={onApprove}
              title="Approve (a)"
              aria-keyshortcuts={active ? 'a' : undefined}
            >
              Approve
            </Btn>
            <Btn
              size="sm"
              variant="ghost"
              disabled={busy}
              icon={<XIcon className="size-3.5" />}
              onClick={onStartReject}
              title="Reject (r)"
              aria-keyshortcuts={active ? 'r' : undefined}
            >
              Reject
            </Btn>
          </div>
        ))}
    </li>
  );
}
