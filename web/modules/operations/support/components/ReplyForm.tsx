import { useId, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import { LockIcon, MailIcon, MessageSquareIcon, SendIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextArea, useToast } from '@linearbits/sdk/ui';
import { createEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSwitch } from '@erp/components/PageKit';
import { usePageKeys } from '@erp/components/pageKeys';
import { blankProblem } from '@erp/components/templates/textTemplate';
import { TextTemplateBar } from '@erp/components/templates/TextTemplateBar';
import { useTemplateFacts } from '@erp/components/templates/useTemplateFacts';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText } from '../lib/records';
import {
  INTERNAL_REPLIES,
  REPLY_CATEGORIES,
  REPLY_LIMIT,
  REPLY_PARTS,
  REPLY_VARIABLES,
} from '../lib/replyParts';
import { REPLY_TEMPLATES } from '../lib/replyTemplates';
import type { ReplyTarget } from '../lib/thread';

/** What a saved reply can say about the ticket without being told. */
export interface TicketFacts {
  readonly customer?: string | undefined;
  readonly ticket?: string | undefined;
  readonly subject?: string | undefined;
}

function whoGetsIt(internal: boolean, target: ReplyTarget | null | undefined): string {
  if (internal) return 'Only your team sees a note. It is never emailed.';
  if (target === undefined) return 'Looking up the customer’s email address…';
  if (target === null)
    return 'The customer’s email address could not be read. Refresh before sending a reply.';
  if (target.emails) return `Emailed to ${target.to}`;
  return `Saved on the ticket only. ${target.reason ?? ''}`.trim();
}

/**
 * Posts a reply to the customer, or an internal note for the team, on one
 * ticket. The server emails the reply to `target`, which the form names before
 * anything is sent; without an address the reply is saved on the ticket only.
 * `r` jumps to the box; leaving the page with a draft asks first. `about` fills
 * the saved replies; one with a blank left in it is not sent.
 */
export function ReplyForm({
  ticketId,
  target,
  about,
  blocked = false,
}: {
  readonly ticketId: string;
  /** Undefined while it loads, null when it could not be read. */
  readonly target: ReplyTarget | null | undefined;
  readonly about?: TicketFacts | undefined;
  readonly blocked?: boolean;
}) {
  const toast = useToast();
  const boxRef = useRef<HTMLTextAreaElement>(null);
  const sendHintId = useId();
  const whoId = useId();
  const submitting = useRef(false);
  const [drafts, setDrafts] = useState({ reply: '', note: '' });
  const [internal, setInternal] = useState(false);
  const kind = internal ? 'note' : 'reply';
  const body = drafts[kind];
  const setBody = (value: string) => setDrafts((current) => ({ ...current, [kind]: value }));
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { facts, currency } = useTemplateFacts({ ...about });
  useUnsavedChanges(Boolean(drafts.reply.trim() || drafts.note.trim()));
  usePageKeys({ r: { run: () => boxRef.current?.focus(), label: 'Write a reply' } });

  const send = async (event?: FormEvent) => {
    event?.preventDefault();
    if (!body.trim() || sending || submitting.current || blocked || (!internal && !target)) return;
    const blanks = internal ? null : blankProblem(body);
    if (blanks) {
      setError(blanks);
      return;
    }
    submitting.current = true;
    setSending(true);
    setError(null);
    try {
      await createEntity('TicketComment', { ticket_id: ticketId, body: body.trim(), internal });
      invalidateErpResources('entity:TicketComment:');
      if (!internal) invalidateErpResources('entity:Ticket:');
      setBody('');
      toast.push(
        internal ? 'Note added' : target?.emails ? 'Reply on its way' : 'Reply saved on the ticket',
        'success',
      );
    } catch (err) {
      setError(errorText(err, 'Could not post it.'));
    } finally {
      submitting.current = false;
      setSending(false);
    }
  };

  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (
      event.key === 'Enter' &&
      (event.metaKey || event.ctrlKey) &&
      !event.nativeEvent.isComposing
    ) {
      event.preventDefault();
      void send();
    }
  };

  return (
    <form
      onSubmit={(e) => void send(e)}
      data-print="hide"
      className={cn(
        'flex flex-col gap-2 rounded-[var(--radius)] border bg-panel p-[var(--erp-panel-pad,0.75rem)]',
        internal ? 'border-dashed border-edge2' : 'border-edge',
      )}
    >
      {error && <ErpFormError>{error}</ErpFormError>}
      <Field label={internal ? 'Internal note (staff only)' : 'Reply'}>
        <TextArea
          ref={boxRef}
          value={body}
          aria-keyshortcuts="r"
          aria-describedby={`${whoId} ${sendHintId}`}
          rows={4}
          disabled={sending}
          maxLength={REPLY_LIMIT}
          placeholder={
            internal ? 'What the team should know' : 'Write the answer the customer gets'
          }
          onChange={(e) => setBody(e.target.value)}
          onKeyDown={onKeyDown}
        />
      </Field>
      <TextTemplateBar
        surface="support-reply"
        label="Saved replies"
        builtIn={REPLY_TEMPLATES}
        parts={REPLY_PARTS}
        categories={REPLY_CATEGORIES}
        variables={REPLY_VARIABLES}
        facts={facts}
        factsLabel="From this ticket"
        currency={currency}
        current={{ body }}
        useLabel="Use this reply"
        saveCategory={internal ? INTERNAL_REPLIES : 'first'}
        disabled={sending}
        onUse={(next, template) => {
          setError(null);
          const value = next['body'] ?? '';
          if (!internal && template?.category === INTERNAL_REPLIES) {
            setDrafts((current) => ({
              ...current,
              note: [current.note, value].filter(Boolean).join('\n\n'),
            }));
            setInternal(true);
          } else setBody(value);
          // Once the sheet has given its focus back.
          requestAnimationFrame(() => boxRef.current?.focus());
        }}
      />
      <p
        id={whoId}
        className={cn(
          chromeText.xs,
          'flex items-center gap-1.5',
          !internal && target && !target.emails ? 'text-warn' : 'text-ink3',
        )}
      >
        {internal ? (
          <LockIcon aria-hidden="true" className="size-3 shrink-0" />
        ) : (
          <MailIcon aria-hidden="true" className="size-3 shrink-0" />
        )}
        <span className="min-w-0 break-words">{whoGetsIt(internal, target)}</span>
      </p>
      <div className="flex flex-wrap items-center gap-2">
        <ErpSwitch
          label="Internal note"
          checked={internal}
          onChange={(value) => {
            setInternal(value);
            setError(null);
          }}
          disabled={sending}
          className="gap-2"
        />
        <span id={sendHintId} className={cn(chromeText.xs, 'text-ink3')}>
          ⌘ or Ctrl + Enter sends
        </span>
        {drafts[internal ? 'reply' : 'note'].trim() && (
          <span className={cn(chromeText.xs, 'text-ink3')}>
            {internal ? 'Reply draft kept' : 'Note draft kept'}
          </span>
        )}
        <Btn
          type="submit"
          variant="primary"
          className="ms-auto"
          icon={
            internal ? (
              <MessageSquareIcon className="size-3.5" />
            ) : (
              <SendIcon className="size-3.5" />
            )
          }
          loading={sending}
          disabled={blocked || !body.trim() || (!internal && !target)}
        >
          {sending
            ? 'Posting…'
            : internal
              ? 'Add note'
              : target && !target.emails
                ? 'Save reply'
                : 'Send reply'}
        </Btn>
      </div>
    </form>
  );
}
