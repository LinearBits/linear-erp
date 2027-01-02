import { useEffect, useRef, useState, type FormEvent, type Ref } from 'react';
import {
  CalendarClockIcon,
  LifeBuoyIcon,
  MailIcon,
  MapPinIcon,
  MessageCircleIcon,
  MessageSquareIcon,
  PhoneIcon,
  PlusIcon,
  StickyNoteIcon,
  UsersIcon,
  type LucideIcon,
} from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  EmptyState,
  Field,
  focusRing,
  INPUT_CLS,
  Pager,
  TextArea,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpFormError, focusFirstInvalid } from '@erp/components/ErpFormError';
import { ErpSection } from '@erp/components/PageKit';
import { LoadFailed } from '@erp/components/HubParts';
import { Timestamp } from '@erp/components/Timestamp';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { fetchInteractions, logInteraction } from '../lib/customerApi';
import {
  INTERACTION_CHANNELS,
  INTERACTION_DIRECTIONS,
  interactionPayload,
  type InteractionDraft,
  type InteractionRow,
} from '../lib/customer360';
import { RowsSkeleton } from './ListParts';

const PAGE_SIZE = 10;

const CHANNEL_ICON: Readonly<Record<string, LucideIcon>> = {
  call: PhoneIcon,
  email: MailIcon,
  meeting: UsersIcon,
  visit: MapPinIcon,
  whatsapp: MessageCircleIcon,
  sms: MessageCircleIcon,
  support: LifeBuoyIcon,
  note: StickyNoteIcon,
};

type Guard = (leave: () => void) => void;
type DraftField = 'subject' | 'body' | 'followUp';

const unguarded: Guard = (leave) => leave();

const EMPTY_DRAFT: InteractionDraft = {
  channel: 'call',
  direction: 'outbound',
  subject: '',
  body: '',
  outcome: '',
  followUp: '',
};

function channelLabel(value: string): string {
  return INTERACTION_CHANNELS.find((c) => c.value === value)?.label ?? value;
}

function directionLabel(value: string): string {
  return INTERACTION_DIRECTIONS.find((d) => d.value === value)?.label ?? value;
}

function Entry({ row }: { readonly row: InteractionRow }) {
  const Icon = CHANNEL_ICON[row.channel] ?? MessageSquareIcon;
  return (
    <li className="flex gap-2.5 py-2.5">
      <span aria-hidden="true" className="erp-chip mt-0.5 size-7">
        <Icon className="size-3.5" />
      </span>
      <div className="min-w-0 flex-1">
        <p className={cn(chromeText.sm, 'font-medium text-ink')}>{row.subject || 'No subject'}</p>
        {row.body && (
          <p className={cn(chromeText.sm, 'mt-0.5 whitespace-pre-line text-ink2')}>{row.body}</p>
        )}
        <p className={cn(chromeText.xs, 'mt-1 flex flex-wrap gap-x-2 gap-y-0.5 text-ink3')}>
          <span>{channelLabel(row.channel)}</span>
          <span>{directionLabel(row.direction)}</span>
          {row.by && <span>{row.by}</span>}
          <Timestamp value={row.at} />
          {row.outcome && <span>Outcome: {row.outcome}</span>}
          {row.followedUpAt ? (
            <span>
              Followed up <Timestamp value={row.followedUpAt} show="day" />
            </span>
          ) : (
            row.followUpAt && (
              <span className="inline-flex items-center gap-1 font-medium text-[var(--eh-ink)]">
                <CalendarClockIcon aria-hidden="true" className="size-3" />
                Follow up <Timestamp value={row.followUpAt} show="day" />
              </span>
            )
          )}
        </p>
      </div>
    </li>
  );
}

function LogForm({
  customerId,
  onDone,
  guard,
  onDraftChange,
}: {
  readonly customerId: string;
  readonly onDone: () => void;
  readonly guard: Guard;
  readonly onDraftChange?: ((dirty: boolean) => void) | undefined;
}) {
  const toast = useToast();
  const formRef = useRef<HTMLFormElement>(null);
  const firstRef = useRef<HTMLSelectElement>(null);
  const [draft, setDraft] = useState<InteractionDraft>(EMPTY_DRAFT);
  const [error, setError] = useState<string | null>(null);
  const [invalid, setInvalid] = useState<{ field: DraftField; error: string } | null>(null);
  const [saving, setSaving] = useState(false);
  const dirty = (Object.keys(EMPTY_DRAFT) as (keyof InteractionDraft)[]).some(
    (key) => draft[key] !== EMPTY_DRAFT[key],
  );
  const set = <K extends keyof InteractionDraft>(key: K, value: InteractionDraft[K]) => {
    setDraft((current) => ({ ...current, [key]: value }));
    if (invalid?.field === key) setInvalid(null);
  };
  const fieldError = (field: DraftField) => (invalid?.field === field ? invalid.error : undefined);

  useEffect(() => {
    firstRef.current?.focus();
  }, []);
  useEffect(() => {
    onDraftChange?.(dirty);
  }, [dirty, onDraftChange]);
  useEffect(() => () => onDraftChange?.(false), [onDraftChange]);
  useEffect(() => {
    if (invalid) focusFirstInvalid(formRef.current, { ariaOnly: true });
  }, [invalid]);

  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (saving) return;
    const built = interactionPayload(customerId, draft);
    if (!built.ok) {
      setInvalid({ field: built.field, error: built.error });
      return;
    }
    setInvalid(null);
    setError(null);
    setSaving(true);
    try {
      await logInteraction(built.payload);
      toast.push('Interaction logged', 'success');
      invalidateErpResources(`customers:interactions:${customerId}:`);
      invalidateErpResources('customers:follow-ups');
      setDraft(EMPTY_DRAFT);
      onDone();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'It was not logged.');
    } finally {
      setSaving(false);
    }
  };

  return (
    <form
      ref={formRef}
      noValidate
      inert={saving}
      onSubmit={(event) => void submit(event)}
      aria-label="Log an interaction"
      data-print="hide"
      className="grid gap-2 border-b border-edge p-[var(--erp-panel-pad,0.75rem)] sm:grid-cols-2"
    >
      <Field label="Channel" dense>
        <select
          ref={firstRef}
          className={INPUT_CLS}
          value={draft.channel}
          onChange={(e) => set('channel', e.target.value as InteractionDraft['channel'])}
        >
          {INTERACTION_CHANNELS.map((c) => (
            <option key={c.value} value={c.value}>
              {c.label}
            </option>
          ))}
        </select>
      </Field>
      <Field label="Direction" dense>
        <select
          className={INPUT_CLS}
          value={draft.direction}
          onChange={(e) => set('direction', e.target.value as InteractionDraft['direction'])}
        >
          {INTERACTION_DIRECTIONS.map((d) => (
            <option key={d.value} value={d.value}>
              {d.label}
            </option>
          ))}
        </select>
      </Field>
      <Field label="Subject" dense required error={fieldError('subject')} className="sm:col-span-2">
        <TextInput
          value={draft.subject}
          maxLength={200}
          autoComplete="off"
          placeholder="Renewal call"
          onChange={(e) => set('subject', e.target.value)}
        />
      </Field>
      <Field
        label="What happened"
        dense
        required
        error={fieldError('body')}
        className="sm:col-span-2"
      >
        <TextArea
          placeholder="Asked for a price on 20 units. I send the quote on Thursday."
          value={draft.body}
          rows={3}
          onChange={(e) => set('body', e.target.value)}
        />
      </Field>
      <Field label="Outcome" dense>
        <TextInput
          value={draft.outcome}
          autoComplete="off"
          placeholder="Wants a revised quote"
          onChange={(e) => set('outcome', e.target.value)}
        />
      </Field>
      <Field
        label="Follow up on"
        dense
        hint="It is on the Follow-ups page that day."
        error={fieldError('followUp')}
      >
        <TextInput
          type="date"
          value={draft.followUp}
          onChange={(e) => set('followUp', e.target.value)}
        />
      </Field>
      {error && <ErpFormError className="sm:col-span-2">{error}</ErpFormError>}
      <div className="flex justify-end gap-2 sm:col-span-2">
        <Btn variant="quiet" onClick={() => guard(onDone)} disabled={saving}>
          Cancel
        </Btn>
        <Btn variant="primary" type="submit" loading={saving}>
          Log interaction
        </Btn>
      </div>
    </form>
  );
}

/** A customer's calls, emails, meetings, and notes, newest first, with a form to log one. */
export function InteractionsPanel({
  customerId,
  canLog,
  compact = false,
  onSeeAll,
  guard = unguarded,
  onDraftChange,
}: {
  readonly customerId: string;
  readonly canLog: boolean;
  /** The overview's short list: the latest three, no paging or form. */
  readonly compact?: boolean;
  /** Opens the full list (the compact list's header link). */
  readonly onSeeAll?: (() => void) | undefined;
  /** Asks before an unsaved interaction is dropped (`useUnsavedChanges`). */
  readonly guard?: Guard | undefined;
  /** Whether the interaction being logged has unsaved edits. */
  readonly onDraftChange?: ((dirty: boolean) => void) | undefined;
}) {
  const [page, setPage] = useState(0);
  const [logging, setLogging] = useState(false);
  const openerRef = useRef<HTMLButtonElement>(null);
  const refocus = useRef(false);
  useEffect(() => {
    if (logging || !refocus.current) return;
    refocus.current = false;
    openerRef.current?.focus();
  }, [logging]);
  const size = compact ? 3 : PAGE_SIZE;
  const resource = useErpResource(
    `customers:interactions:${customerId}:${compact ? 'latest' : page}`,
    (signal) => fetchInteractions(customerId, compact ? 1 : page + 1, size, signal),
  );
  const rows = resource.data?.items ?? [];
  const total = resource.data?.total ?? 0;
  const pageCount = Math.ceil(total / PAGE_SIZE);
  const mayLog = canLog && !compact && !logging;
  const startLogging = (ref?: Ref<HTMLButtonElement>) => (
    <Btn
      ref={ref}
      size="xs"
      variant="primary"
      icon={<PlusIcon className="size-3" />}
      onClick={() => setLogging(true)}
    >
      Log interaction
    </Btn>
  );

  return (
    <ErpSection
      id={compact ? 'latest-interactions' : 'interactions'}
      title={compact ? 'Latest interactions' : 'Interactions'}
      icon={MessageSquareIcon}
      collapsible={!logging}
      count={!compact && resource.data ? total : undefined}
      actions={
        compact && onSeeAll ? (
          <button
            tabIndex={0}
            type="button"
            onClick={onSeeAll}
            className={cn(
              chromeText.xs,
              focusRing,
              'rounded font-medium text-[var(--eh-ink)] hover:underline',
            )}
          >
            All interactions
          </button>
        ) : mayLog ? (
          startLogging(openerRef)
        ) : undefined
      }
      resetKeys={[page]}
    >
      {logging && (
        <LogForm
          customerId={customerId}
          guard={guard}
          onDraftChange={onDraftChange}
          onDone={() => {
            refocus.current = true;
            setLogging(false);
            setPage(0);
          }}
        />
      )}
      <div className="px-[var(--erp-panel-pad,0.75rem)]">
        {resource.data && resource.lastError && (
          <RefreshFailed
            quiet
            what="the latest interactions"
            error={resource.lastError}
            onRetry={resource.reload}
          />
        )}
        {resource.error && !resource.data ? (
          <LoadFailed
            bare
            title="Could not load interactions."
            error={resource.error}
            onRetry={resource.reload}
          />
        ) : resource.loading && rows.length === 0 ? (
          <RowsSkeleton className="gap-3 py-3" rowClassName="h-10" label="Loading interactions" />
        ) : rows.length === 0 ? (
          <EmptyState
            className="py-8"
            icon={<MessageSquareIcon />}
            title="No interactions yet"
            hint="Calls, emails, visits, and notes about this customer appear here."
            action={mayLog ? startLogging() : undefined}
          />
        ) : (
          <ol className="flex flex-col divide-y divide-edge" aria-label="Interactions">
            {rows.map((row, i) => (
              <Entry key={row.id || i} row={row} />
            ))}
          </ol>
        )}
      </div>
      {!compact && pageCount > 1 && (
        <Pager
          className="border-t border-edge py-2"
          page={page}
          pageCount={pageCount}
          onPageChange={setPage}
          label="Interaction pages"
        />
      )}
    </ErpSection>
  );
}
