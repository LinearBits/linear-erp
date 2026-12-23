import type { ReactNode } from 'react';
import { ChevronRightIcon, FileTextIcon, GiftIcon, LifeBuoyIcon } from 'lucide-react';
import { chromeText, cn, EmptyState, focusRing } from '@linearbits/sdk/ui';
import type { ErpFieldOption } from '@erp/kit/entity';
import { StatusChip } from '@erp/components/CommerceBlocks';
import type { CustomerPaper, CustomerPoints, CustomerTicket } from '@erp/platform/customerPageApi';

/* The words are a customer's: what a status means to them, not to the desk. */

const STATUS: Readonly<Record<string, Omit<ErpFieldOption, 'value'>>> = {
  sent: { label: 'To pay', tone: 'warn' },
  partially_paid: { label: 'Partly paid', tone: 'warn' },
  overdue: { label: 'Overdue', tone: 'bad' },
  paid: { label: 'Paid', tone: 'good' },
  voided: { label: 'Cancelled', tone: 'neutral' },
  cancelled: { label: 'Cancelled', tone: 'neutral' },
  pending: { label: 'Received', tone: 'accent' },
  pending_approval: { label: 'Received', tone: 'accent' },
  confirmed: { label: 'Confirmed', tone: 'accent' },
  processing: { label: 'In progress', tone: 'accent' },
  invoiced: { label: 'Invoiced', tone: 'good' },
  completed: { label: 'Completed', tone: 'good' },
  refunded: { label: 'Refunded', tone: 'neutral' },
  partially_refunded: { label: 'Partly refunded', tone: 'neutral' },
};

const TICKET_STATUS: Readonly<Record<string, Omit<ErpFieldOption, 'value'>>> = {
  open: { label: 'Open', tone: 'accent' },
  new: { label: 'Open', tone: 'accent' },
  triaged: { label: 'Open', tone: 'accent' },
  planned: { label: 'Planned', tone: 'accent' },
  in_progress: { label: 'In progress', tone: 'accent' },
  pending: { label: 'Waiting', tone: 'warn' },
  resolved: { label: 'Solved', tone: 'good' },
  closed: { label: 'Closed', tone: 'neutral' },
  declined: { label: 'Closed', tone: 'neutral' },
  duplicate: { label: 'Closed', tone: 'neutral' },
};

function option(
  words: Readonly<Record<string, Omit<ErpFieldOption, 'value'>>>,
  status: string,
): ErpFieldOption {
  const known = words[status];
  return known
    ? { value: status, ...known }
    : { value: status, label: status.replace(/_/g, ' '), tone: 'neutral' };
}

export const ticketStatus = (status: string) => option(TICKET_STATUS, status);

/** An invoice's own state, or what is still owed of it. */
function paperStatus(paper: CustomerPaper): ErpFieldOption {
  if (paper.overdue) return option(STATUS, 'overdue');
  if (paper.document === 'invoice' && paper.status === 'sent' && !paper.owed)
    return { value: 'issued', label: 'Issued', tone: 'neutral' };
  return option(STATUS, paper.status);
}

const day = (iso: string) =>
  new Intl.DateTimeFormat(undefined, { dateStyle: 'medium' }).format(new Date(iso));

function Newest({ shown, most }: { readonly shown: number; readonly most: number }) {
  if (shown < most) return null;
  return <p className={cn(chromeText.sm, 'm-0 text-ink3')}>{`These are the newest ${most}.`}</p>;
}

function Rows({ label, children }: { readonly label: string; readonly children: ReactNode }) {
  return (
    <ul
      aria-label={label}
      className="m-0 flex list-none flex-col divide-y divide-edge p-0 [&>li]:py-3 [&>li:first-child]:pt-0 [&>li:last-child]:pb-0"
    >
      {children}
    </ul>
  );
}

function OpenRow({
  onOpen,
  children,
}: {
  readonly onOpen: (() => void) | null;
  readonly children: ReactNode;
}) {
  const look = 'flex w-full min-w-0 items-center gap-3 text-start';
  if (!onOpen) return <div className={look}>{children}</div>;
  return (
    <button
      type="button"
      tabIndex={0}
      className={cn(focusRing, look, 'cursor-pointer rounded-md hover:bg-panel2')}
      onClick={onOpen}
    >
      {children}
      <ChevronRightIcon aria-hidden="true" className="size-4 shrink-0 text-ink3 rtl:rotate-180" />
    </button>
  );
}

export function PaperList({
  papers,
  most,
  empty,
  onOpen,
}: {
  readonly papers: readonly CustomerPaper[];
  readonly most: number;
  readonly empty: string;
  readonly onOpen: (paper: CustomerPaper) => void;
}) {
  if (papers.length === 0) return <EmptyState icon={<FileTextIcon />} title={empty} />;
  return (
    <>
      <Rows label="Papers">
        {papers.map((paper) => (
          <li key={`${paper.document ?? ''}.${paper.id}`}>
            <OpenRow onOpen={paper.document ? () => onOpen(paper) : null}>
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span className="text-sm font-medium wrap-anywhere text-ink">
                  {`${paper.title} ${paper.number}`}
                </span>
                <span className={cn(chromeText.sm, 'text-ink3')}>{paper.date}</span>
                {paper.owed && (
                  <span className={cn(chromeText.sm, paper.overdue ? 'text-bad' : 'text-ink2')}>
                    {paper.due ? `${paper.owed} to pay by ${paper.due}` : `${paper.owed} to pay`}
                  </span>
                )}
              </span>
              <span className="flex shrink-0 flex-col items-end gap-1">
                <span className="text-sm font-medium text-ink tabular-nums">{paper.total}</span>
                <StatusChip option={paperStatus(paper)} />
              </span>
            </OpenRow>
          </li>
        ))}
      </Rows>
      <Newest shown={papers.length} most={most} />
    </>
  );
}

const points = new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 });
const change = new Intl.NumberFormat(undefined, {
  maximumFractionDigits: 2,
  signDisplay: 'exceptZero',
});

export function PointsPanel({
  points: standing,
  most,
}: {
  readonly points: CustomerPoints;
  readonly most: number;
}) {
  return (
    <>
      <p className="m-0 flex flex-wrap items-baseline gap-x-2 text-sm text-ink2">
        <span className="text-2xl font-semibold text-ink tabular-nums">
          {points.format(standing.points)}
        </span>
        points
        {standing.tier && <span>{`· ${standing.tier}`}</span>}
      </p>
      {standing.changes.length === 0 ? (
        <EmptyState icon={<GiftIcon />} title="No points earned or used yet" />
      ) : (
        <Rows label="Points earned and used">
          {standing.changes.map((move, index) => (
            <li key={index} className="flex min-w-0 items-baseline gap-3 text-sm">
              <span className="min-w-0 flex-1 wrap-anywhere text-ink">
                {move.why}
                <span className={cn(chromeText.sm, 'block text-ink3')}>{day(move.at)}</span>
              </span>
              <span className="shrink-0 font-medium text-ink tabular-nums">
                {change.format(move.points)}
              </span>
            </li>
          ))}
        </Rows>
      )}
      <Newest shown={standing.changes.length} most={most} />
    </>
  );
}

export function TicketList({
  tickets,
  most,
  onOpen,
}: {
  readonly tickets: readonly CustomerTicket[];
  readonly most: number;
  readonly onOpen: (id: string) => void;
}) {
  if (tickets.length === 0)
    return <EmptyState icon={<LifeBuoyIcon />} title="No support requests yet" />;
  return (
    <>
      <Rows label="Support requests">
        {tickets.map((ticket) => (
          <li key={ticket.id}>
            <OpenRow onOpen={() => onOpen(ticket.id)}>
              <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                <span dir="auto" className="text-sm font-medium wrap-anywhere text-ink">
                  {ticket.subject}
                </span>
                <span className={cn(chromeText.sm, 'text-ink3')}>
                  {[ticket.number, day(ticket.opened_at)].filter(Boolean).join(' · ')}
                </span>
              </span>
              <span className="shrink-0">
                <StatusChip option={ticketStatus(ticket.status)} />
              </span>
            </OpenRow>
          </li>
        ))}
      </Rows>
      <Newest shown={tickets.length} most={most} />
    </>
  );
}
