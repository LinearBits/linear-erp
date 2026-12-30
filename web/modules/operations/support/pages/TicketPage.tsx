import { useEffect, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowUpCircleIcon,
  CheckCircle2Icon,
  MessagesSquareIcon,
  PencilIcon,
  TicketIcon,
  XCircleIcon,
} from 'lucide-react';
import {
  Btn,
  Chip,
  chromeText,
  cn,
  EmptyState,
  focusRing,
  INPUT_CLS,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { humanize, type ErpEntityField, type ErpRecord } from '@erp/kit/entity';
import { countOf, formatCount } from '@erp/kit/format';
import { callErpFunction, getEntity, listEntities } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ArchivedRibbon } from '@erp/components/ArchivedRibbon';
import { AttachmentsPanel } from '@erp/components/AttachmentsPanel';
import { ButtonLink } from '@erp/components/ButtonLink';
import { usePageKeys } from '@erp/components/pageKeys';
import { ErpLoading } from '@erp/components/ErpLoading';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, SearchField } from '@erp/components/HubParts';
import { RecordLoadFailed } from '@erp/components/RecordLoadFailed';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { ErpSection, ErpStack, ErpSwitch, ErpToolbar, SplitView } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Timestamp } from '@erp/components/Timestamp';
import { RecordAutomationBar } from '@erp/components/RecordAutomationBar';
import { errorText, textOf } from '../lib/records';
import {
  PRIORITY_LABEL,
  priorityOf,
  resolutionClock,
  responseClock,
  slaTargetsFor,
} from '../lib/sla';
import {
  STEP_DONE,
  STEP_LABEL,
  SUPPORT_KINDS,
  SUPPORT_REFS,
  supportMove,
  supportStepPayload,
  type SupportMove,
} from '../lib/supportBoard';
import {
  buildThread,
  COMMENT_FIELDS,
  filterThread,
  firstReplyAt,
  isSending,
  threadStats,
  type ReplyTarget,
} from '../lib/thread';
import { ReplyForm } from '../components/ReplyForm';
import { StepSheet, useSupportStep } from '../components/StepSheet';
import { Bubble, SlaRow } from '../components/ticketParts';
import { useNow } from '../components/useNow';

const KIND = SUPPORT_KINDS.find((k) => k.id === 'tickets')!;
const COMMENT_LIMIT = 200;
const SENDING_RECHECK_MS = 3000;

const AUTHOR_REFS: readonly ErpEntityField[] = [
  { key: 'author_id', label: 'Author', type: 'ref', refEntity: 'User' },
];

const STATUS: Readonly<
  Record<string, { label: string; tone: 'warn' | 'accent' | 'good' | 'muted' }>
> = {
  open: { label: 'Open', tone: 'warn' },
  pending: { label: 'Escalated', tone: 'accent' },
  resolved: { label: 'Resolved', tone: 'good' },
  closed: { label: 'Closed', tone: 'muted' },
};

const STEP_ICON = {
  escalate: ArrowUpCircleIcon,
  resolve: CheckCircle2Icon,
  close: XCircleIcon,
} as const;
const STEP_TARGET = { escalate: 'pending', resolve: 'resolved', close: 'closed' } as const;

/**
 * `/erp/support/ticket?id=<id>`: one help-desk ticket as a conversation —
 * the request, the replies and internal notes (`TicketComment`), the reply
 * box, its first-reply and resolution clocks, and its escalate, resolve and
 * close steps.
 */
export default function TicketPage() {
  const [id] = useQueryParam('id', '');
  return <TicketConversation key={id} id={id} />;
}

function TicketConversation({ id }: { readonly id: string }) {
  const can = useErpCan();
  const toast = useToast();
  const [showNotes, setShowNotes] = useScreenPref<boolean>('showNotes', true);
  const [query, setQuery] = useState('');
  const [scope, setScope] = useState('');
  const messages = useRef<HTMLOListElement>(null);
  const resending = useRef(false);

  const ticket = useReviewResource(id ? `entity:Ticket:support-thread:${id}` : null, (signal) =>
    getEntity('Ticket', id, signal),
  );
  const canReadComments = can('ticketcomments:view');
  const comments = useReviewResource(
    id && canReadComments ? `entity:TicketComment:support-thread:${id}` : null,
    (signal) =>
      listEntities('TicketComment', {
        size: COMMENT_LIMIT,
        sort: 'created_at',
        filter: { ticket_id: id },
        fields: COMMENT_FIELDS,
        signal,
      }),
  );
  const record = ticket.data;
  const commentRows = useMemo(() => comments.data?.items ?? [], [comments.data]);
  const refs = useRefLabels(SUPPORT_REFS, record ? [record] : []);
  const authors = useRefLabels(AUTHOR_REFS, commentRows);
  const thread = useMemo(
    () => (record ? buildThread(record, commentRows) : []),
    [record, commentRows],
  );
  const stats = useMemo(() => threadStats(thread), [thread]);
  const now = useNow();

  const open = record && textOf(record, 'status').toLowerCase() !== 'closed';
  const mayReply = can('ticketcomments:create');
  const target = useReviewResource(
    open && mayReply ? `fn:getTicketReplyTarget:${id}` : null,
    (signal) => callErpFunction<ReplyTarget>('getTicketReplyTarget', { ticket_id: id }, signal),
  );
  const ticketError = ticket.lastError ?? ticket.error;
  const commentsError = comments.lastError ?? comments.error;
  const targetError = target.lastError ?? target.error;
  const recipient = targetError ? null : target.loading ? undefined : target.data;
  const canResend = open && mayReply && recipient?.emails && !ticketError && !commentsError;

  // A reply leaves a moment after it is posted: look again until it has.
  const reloadComments = comments.reload;
  const commentsReadAt = comments.updatedAt;
  useEffect(() => {
    if (!isSending(thread, Date.now())) return undefined;
    const timer = window.setTimeout(reloadComments, SENDING_RECHECK_MS);
    return () => window.clearTimeout(timer);
  }, [thread, commentsReadAt, reloadComments]);

  const [sendingId, setSendingId] = useState('');
  const sendAgain = async (commentId: string) => {
    if (sendingId || resending.current || !canResend) return;
    resending.current = true;
    setSendingId(commentId);
    try {
      await callErpFunction('resendTicketReply', { id: commentId });
      toast.push('Reply on its way', 'success');
    } catch (err) {
      toast.push(errorText(err, 'The reply could not be sent.'), 'error');
    } finally {
      resending.current = false;
      setSendingId('');
      comments.reload();
    }
  };

  const refresh = () => {
    ticket.reload();
    comments.reload();
    target.reload();
  };
  usePageKeys({ u: { run: refresh, label: 'Refresh ticket' } }, Boolean(id));

  const runStep = async (target: ErpRecord, move: SupportMove, reason: string) => {
    await callErpFunction(KIND.fns[move.step], supportStepPayload(target, reason));
    invalidateErpResources('entity:Ticket:');
    toast.push(STEP_DONE[move.step], 'success');
  };
  const stepper = useSupportStep(runStep);

  if (!id || (!record && ticket.error)) {
    return (
      <ErpPage size="default" icon={TicketIcon} eyebrow="Support" title="Ticket">
        {id ? (
          <RecordLoadFailed
            noun="ticket"
            title="This ticket could not load"
            record={ticket}
            onRetry={refresh}
            back={{ to: erpModulePath('support', 'tickets'), label: 'All tickets' }}
          />
        ) : (
          <EmptyState
            icon={<TicketIcon />}
            title="No ticket picked"
            hint="Open a ticket from the desk, the queue or the tickets list."
            action={
              <ButtonLink to={erpModulePath('support', 'queue')} variant="primary">
                Go to the queue
              </ButtonLink>
            }
          />
        )}
      </ErpPage>
    );
  }
  if (!record) {
    return (
      <ErpPage size="default" icon={TicketIcon} eyebrow="Support" title="Ticket">
        <ErpLoading label="Loading the ticket" />
      </ErpPage>
    );
  }

  const status = textOf(record, 'status').toLowerCase();
  const statusMeta = STATUS[status];
  const priority = priorityOf(record);
  const number = textOf(record, 'ticket_number');
  const customerId = textOf(record, 'customer_id');
  const customer = customerId ? (refs.get(customerId) ?? 'Customer') : '';
  const visible = showNotes ? thread : thread.filter((entry) => entry.kind !== 'note');
  const shownThread = filterThread(visible, query, scope, authors, customer);
  const jumpToLatest = () => {
    const last = messages.current?.lastElementChild;
    if (last instanceof HTMLElement) {
      last.focus({ preventScroll: true });
      last.scrollIntoView({ block: 'nearest' });
    }
  };
  const assigneeId = textOf(record, 'assigned_to_id');
  const openedAt = textOf(record, 'opened_at') || textOf(record, 'created_at');
  const category = textOf(record, 'category');
  const resolvedAt = textOf(record, 'resolved_at');
  const resolutionText = textOf(record, 'resolution');
  const mayStep = can('tickets:edit') && !ticketError;
  const mayComment = mayReply && status !== 'closed';
  const moves = (['escalate', 'resolve', 'close'] as const)
    .map((step) => supportMove(status, STEP_TARGET[step]))
    .filter((move): move is SupportMove => move !== null);
  const targets = slaTargetsFor(record);
  const response = responseClock(record, firstReplyAt(record, commentRows), now);
  const resolution = resolutionClock(record, now);
  const commentsLink = `${erpModulePath('support', 'comments')}?f.ticket_id=${encodeURIComponent(id)}`;

  const inspector = (
    <div>
      <ErpSection
        id="service-clocks"
        title="Service clocks"
        level={3}
        padded
        flush
        bodyClassName="flex flex-col gap-3"
      >
        <SlaRow title="First reply" clock={response} />
        <SlaRow title="Resolution" clock={resolution} />
        <p className={cn(chromeText.xs, 'text-ink3')}>
          {`${targets.fromPolicy ? 'Policy targets' : `${PRIORITY_LABEL[priority]} priority targets`}: a reply within ${formatCount(response.targetHours)} h and a resolution within ${formatCount(resolution.targetHours)} h of opening.${targets.escalationRole ? ` Escalates to ${targets.escalationRole.replace(/_/g, ' ')}.` : ''} Internal notes do not count as a reply.`}
        </p>
      </ErpSection>
      <ErpSection id="ticket-facts" title="Ticket" level={3} padded flush>
        <dl className={cn(chromeText.sm, 'm-0 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1')}>
          <dt className="text-ink3">Number</dt>
          <dd className="m-0 text-end font-mono text-ink">{number || '—'}</dd>
          {category && (
            <>
              <dt className="text-ink3">Category</dt>
              <dd className="m-0 truncate text-end text-ink">{humanize(category)}</dd>
            </>
          )}
          <dt className="text-ink3">Assigned to</dt>
          <dd className="m-0 truncate text-end text-ink">
            {assigneeId ? (refs.get(assigneeId) ?? 'Someone') : 'Nobody yet'}
          </dd>
          <dt className="text-ink3">Opened</dt>
          <dd className="m-0 text-end text-ink tabular-nums">
            {openedAt ? <Timestamp value={openedAt} /> : '—'}
          </dd>
          {resolvedAt && (
            <>
              <dt className="text-ink3">Resolved</dt>
              <dd className="m-0 text-end text-ink tabular-nums">
                <Timestamp value={resolvedAt} />
              </dd>
            </>
          )}
        </dl>
      </ErpSection>
      {canReadComments && (
        <p
          className={cn(
            chromeText.xs,
            'flex items-center gap-1.5 border-t border-edge px-[var(--erp-panel-pad,0.75rem)] py-2',
          )}
        >
          <MessagesSquareIcon aria-hidden="true" className="size-3.5 text-ink3" />
          <Link to={commentsLink} className={cn(focusRing, 'text-[var(--eh-ink)] hover:underline')}>
            Every comment on this ticket
          </Link>
        </p>
      )}
    </div>
  );

  return (
    <ErpPage
      size="default"
      icon={TicketIcon}
      eyebrow="Support"
      title={textOf(record, 'subject') || 'Untitled ticket'}
      description={[
        number,
        customer && `from ${customer}`,
        textOf(record, 'channel') && `by ${textOf(record, 'channel')}`,
      ]
        .filter(Boolean)
        .join(' · ')}
      actions={
        <>
          {mayStep &&
            moves.map((move) => {
              const Icon = STEP_ICON[move.step];
              return (
                <Btn
                  key={move.step}
                  variant={move.step === 'resolve' ? 'primary' : 'ghost'}
                  icon={<Icon className="size-3.5" />}
                  disabled={stepper.stepping}
                  onClick={() => void stepper.start(record, move)}
                >
                  {STEP_LABEL[move.step]}
                </Btn>
              );
            })}
          {mayStep && (
            <ButtonLink
              to={`${erpModulePath('support', 'tickets')}?record=${encodeURIComponent(id)}`}
              variant="ghost"
              icon={<PencilIcon className="size-3.5" />}
            >
              Details
            </ButtonLink>
          )}
          <RefreshButton
            loading={ticket.loading || comments.loading}
            onClick={refresh}
            updatedAt={[ticket.updatedAt, comments.updatedAt]}
          />
        </>
      }
    >
      <RecordAutomationBar
        entity="Ticket"
        recordId={id}
        recordLabel={textOf(record, 'subject')}
        record={record}
        className="mb-[var(--erp-section-gap,0.75rem)]"
      />
      <SplitView
        inspectorTitle="Ticket details"
        inspector={inspector}
        width="18rem"
        inspectorResetKeys={[id]}
      >
        <ErpStack as="section" aria-label="Conversation" className="min-w-0">
          <ArchivedRibbon record={record} />
          <ErpToolbar
            label="Ticket summary"
            sticky
            start={
              <>
                {statusMeta && <Chip tone={statusMeta.tone}>{statusMeta.label}</Chip>}
                <Chip
                  tone={priority === 'urgent' ? 'bad' : priority === 'high' ? 'warn' : 'muted'}
                  icon={null}
                >
                  {`${PRIORITY_LABEL[priority]} priority`}
                </Chip>
                {customerId && can('customers:view') && (
                  <Link
                    to={`${erpModulePath('customers', 'profile')}?id=${encodeURIComponent(customerId)}`}
                    className={cn(chromeText.sm, focusRing, 'text-[var(--eh-ink)] hover:underline')}
                  >
                    {customer}
                  </Link>
                )}
              </>
            }
            end={
              <>
                <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')}>
                  {`${countOf(stats.replies, 'reply', 'replies')} · ${countOf(stats.notes, 'note')}`}
                </span>
                <ErpSwitch
                  label="Show internal notes"
                  checked={showNotes}
                  onChange={(value) => {
                    setShowNotes(value);
                    if (!value && scope === 'note') setScope('');
                  }}
                />
              </>
            }
          />

          {ticketError && (
            <LoadFailed
              title="The ticket could not refresh"
              error={ticketError}
              onRetry={ticket.reload}
            />
          )}
          {commentsError && (
            <LoadFailed
              title="The replies could not load"
              error={commentsError}
              onRetry={comments.reload}
            />
          )}
          {canReadComments && comments.data && (
            <ErpToolbar
              label="Find messages"
              start={
                <>
                  <SearchField
                    label="Search conversation"
                    value={query}
                    placeholder="Message, author or address"
                    onChange={setQuery}
                    onClear={() => setQuery('')}
                    className="w-full max-w-xs"
                    slashFocus
                  />
                  <select
                    className={cn(INPUT_CLS, 'erp-select w-auto')}
                    aria-label="Message type"
                    value={scope}
                    onChange={(event) => setScope(event.target.value)}
                  >
                    <option value="">All messages</option>
                    <option value="reply">Replies</option>
                    {showNotes && <option value="note">Internal notes</option>}
                    <option value="undelivered">Undelivered replies</option>
                  </select>
                  <span className={cn(chromeText.xs, 'text-ink3')}>
                    {shownThread.length} of {visible.length} shown
                  </span>
                  <Btn
                    size="sm"
                    variant="quiet"
                    disabled={!shownThread.length}
                    onClick={jumpToLatest}
                  >
                    Latest shown
                  </Btn>
                </>
              }
            />
          )}
          <PanelBoundary what="the conversation" resetKeys={[id, showNotes, query, scope]}>
            <ol
              ref={messages}
              aria-label="Messages"
              aria-busy={comments.loading || undefined}
              className="flex flex-col gap-[var(--erp-gap,0.5rem)]"
            >
              {shownThread.map((entry) => (
                <Bubble
                  key={entry.id}
                  entry={entry}
                  author={entry.authorId ? (authors.get(entry.authorId) ?? '') : ''}
                  customer={customer}
                  onSend={canResend ? (commentId) => void sendAgain(commentId) : undefined}
                  recipient={recipient?.to}
                  sending={sendingId === entry.id}
                />
              ))}
            </ol>
            {!shownThread.length && (
              <EmptyState
                icon={<MessagesSquareIcon />}
                title="No matching messages"
                action={
                  <Btn
                    variant="quiet"
                    onClick={() => {
                      setQuery('');
                      setScope('');
                    }}
                  >
                    Clear filters
                  </Btn>
                }
              />
            )}
          </PanelBoundary>
          {comments.loading && !comments.data && (
            <div className="flex flex-col gap-[var(--erp-gap,0.5rem)] ps-6 sm:ps-16">
              <Skeleton className="h-16 w-full" ariaLabel="Loading the replies" />
              <Skeleton className="h-12 w-4/5 self-end" />
            </div>
          )}
          {(comments.data?.total ?? 0) > COMMENT_LIMIT && (
            <p className={cn(chromeText.xs, 'text-ink3')}>
              {`The first ${formatCount(COMMENT_LIMIT)} of ${formatCount(comments.data?.total ?? 0)} messages show here. `}
              <Link to={commentsLink} className={cn(focusRing, 'text-[var(--eh-ink)] underline')}>
                See them all
              </Link>
            </p>
          )}

          {(status === 'resolved' || status === 'closed') && resolutionText && (
            <div className="rounded-[var(--radius)] border border-[var(--eh-line)] bg-goodbg px-3 py-2">
              <p className={cn(chromeText.xs, 'font-semibold text-good')}>Resolution</p>
              <p className={cn(chromeText.sm, 'break-words whitespace-pre-wrap text-ink')}>
                {resolutionText}
              </p>
            </div>
          )}

          {mayComment && targetError && (
            <LoadFailed
              title="The email address could not load"
              error={targetError}
              onRetry={target.reload}
            />
          )}
          {mayComment ? (
            <ReplyForm
              key={id}
              ticketId={id}
              target={recipient}
              blocked={Boolean(ticketError)}
              about={{
                customer: customerId ? (refs.get(customerId) ?? '') : '',
                ticket: number,
                subject: textOf(record, 'subject'),
              }}
            />
          ) : (
            status === 'closed' && (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                This ticket is closed. Open a new ticket to pick the conversation up again.
              </p>
            )
          )}
        </ErpStack>
      </SplitView>
      <AttachmentsPanel entity="Ticket" recordId={id} />

      <StepSheet
        state={stepper.sheet}
        name={number || 'ticket'}
        subtitle={textOf(record, 'subject')}
      />
    </ErpPage>
  );
}
