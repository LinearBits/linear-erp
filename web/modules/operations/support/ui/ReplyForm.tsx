import { useId, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import { MessageSquareIcon, SendIcon } from 'lucide-react';
import { Btn, chromeText, cn, Field, TextArea, useToast } from '@linearbits/sdk/ui';
import { createEntity } from '@erp-platform/api/client';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpSwitch } from '@erp/components/PageKit';
import { usePageKeys } from '@erp/components/pageKeys';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { errorText } from '../lib/records';

/**
 * Posts a reply to the customer, or an internal note for the team, on one
 * ticket. `r` jumps to the box; leaving the page with a draft asks first.
 */
export function ReplyForm({ ticketId }: { readonly ticketId: string }) {
  const toast = useToast();
  const boxRef = useRef<HTMLTextAreaElement>(null);
  const sendHintId = useId();
  const [body, setBody] = useState('');
  const [internal, setInternal] = useState(false);
  const [sending, setSending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  useUnsavedChanges(body.trim() !== '');
  usePageKeys({ r: { run: () => boxRef.current?.focus(), label: 'Write a reply' } });

  const send = async (event?: FormEvent) => {
    event?.preventDefault();
    if (!body.trim() || sending) return;
    setSending(true);
    setError(null);
    try {
      await createEntity('TicketComment', { ticket_id: ticketId, body: body.trim(), internal });
      invalidateErpResources('entity:TicketComment:');
      setBody('');
      toast.push(internal ? 'Note added' : 'Reply posted', 'success');
    } catch (err) {
      setError(errorText(err, 'Could not post it.'));
    } finally {
      setSending(false);
    }
  };

  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) void send();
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
          aria-describedby={sendHintId}
          rows={4}
          maxLength={10000}
          placeholder={
            internal ? 'What the team should know' : 'Write the answer the customer gets'
          }
          onChange={(e) => setBody(e.target.value)}
          onKeyDown={onKeyDown}
        />
      </Field>
      <div className="flex flex-wrap items-center gap-2">
        <ErpSwitch
          label="Internal note"
          checked={internal}
          onChange={setInternal}
          disabled={sending}
          className="gap-2"
        />
        <span id={sendHintId} className={cn(chromeText.xs, 'text-ink3')}>
          ⌘ or Ctrl + Enter sends
        </span>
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
          disabled={!body.trim()}
        >
          {sending ? 'Posting…' : internal ? 'Add note' : 'Send reply'}
        </Btn>
      </div>
    </form>
  );
}
