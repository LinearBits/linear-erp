import { Clock3Icon, InboxIcon, SendIcon } from 'lucide-react';
import { Btn, EmptyState } from '@linearbits/sdk/ui';
import { NoMatches } from '@erp/components/HubParts';
import { requestLabel } from '../lib/approvalChain';
import type { InboxBox, inboxEmptyReason } from '../lib/approvalInbox';

const EMPTY: Readonly<Record<InboxBox, { title: string; hint: string }>> = {
  waiting: {
    title: 'Nothing is waiting for a decision',
    hint: 'Requests appear here when a leave request, purchase order or payroll run needs approval.',
  },
  decided: { title: 'No decisions yet', hint: 'Approved and rejected requests show here.' },
  mine: {
    title: 'You have not asked for any approval',
    hint: 'Records you send for approval show here with what became of them.',
  },
};

/**
 * What the inbox says when nothing is shown, with the way back to something
 * that is: a kind filter that hides every request is a filtered-empty
 * naming the kind (clearing the kind and the overdue switch), nothing overdue
 * says so, and an empty box keeps its first-run message.
 */
export function InboxEmpty({
  reason,
  box,
  type,
  canView,
  onClear,
  onBox,
}: {
  readonly reason: ReturnType<typeof inboxEmptyReason>;
  readonly box: InboxBox;
  /** The kind picked (`entity_type`), '' for every kind. */
  readonly type: string;
  readonly canView: boolean;
  readonly onClear: () => void;
  readonly onBox: (box: InboxBox) => void;
}) {
  if (reason === 'kind') {
    return (
      <NoMatches
        title={`No ${requestLabel(type).toLowerCase()} requests here`}
        hint="Other kinds of request are listed."
        onClear={onClear}
      />
    );
  }
  if (reason === 'overdue') {
    return (
      <EmptyState
        icon={<Clock3Icon />}
        title="Nothing is overdue"
        hint="Every waiting request is still within its stage’s time limit."
        action={
          <Btn variant="quiet" onClick={onClear}>
            Show every waiting request
          </Btn>
        }
      />
    );
  }
  const next: InboxBox = box === 'waiting' ? 'decided' : 'waiting';
  return (
    <EmptyState
      icon={box === 'mine' ? <SendIcon /> : <InboxIcon />}
      title={EMPTY[box].title}
      hint={EMPTY[box].hint}
      action={
        canView ? (
          <Btn variant="quiet" onClick={() => onBox(next)}>
            {next === 'decided' ? 'See decided requests' : 'See what is waiting'}
          </Btn>
        ) : undefined
      }
    />
  );
}
