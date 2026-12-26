import { useState } from 'react';
import {
  ArrowLeftIcon,
  CheckIcon,
  ClipboardCopyIcon,
  Link2Icon,
  Link2OffIcon,
  LockIcon,
  RefreshCwIcon,
  UnlockIcon,
  UsersIcon,
  WifiIcon,
  WifiOffIcon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { formatCount, formatList } from '@erp/kit/format';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ConfirmDialog } from '@erp/components/Sheet';
import {
  endInterviewSession,
  reopenInterviewSession,
  rotateInterviewToken,
  setInterviewGuestLink,
  updateInterviewSession,
  type InterviewSession,
} from '../lib/data';
import { isLiveSession, type RoomPeer } from '../lib/interviews';
import { errorText, recruitmentPath } from '../lib/links';
import { SessionStatusChip, useCopyGuestLink, useGuardedLink } from '../components/InterviewParts';
import type { RoomSocketState } from './useRoomSocket';

/** The room's header actions: guest link, canvas lock, and ending or reopening it. */
export function RoomActions({
  session,
  canEdit,
  onReload,
  guardLeave,
}: {
  readonly session: InterviewSession;
  readonly canEdit: boolean;
  readonly onReload: () => void;
  /** Runs `leave` once unsaved edits are dealt with (asks first while there are some). */
  readonly guardLeave?: ((leave: () => void) => void) | undefined;
}) {
  const toast = useToast();
  const leaveTo = useGuardedLink(guardLeave);
  const { copied, copy } = useCopyGuestLink(session.guestToken);
  const [busy, setBusy] = useState<string | null>(null);
  const [confirmRotate, setConfirmRotate] = useState(false);
  const live = isLiveSession(session);

  const run = async (key: string, work: () => Promise<unknown>, done: string) => {
    setBusy(key);
    try {
      await work();
      invalidateErpResources('recruitment:interviews:');
      onReload();
      toast.push(done, 'success');
    } catch (err) {
      toast.push(errorText(err, 'Action failed.'), 'error');
    } finally {
      setBusy(null);
    }
  };

  return (
    <>
      <ButtonLink
        to={recruitmentPath('interviews')}
        icon={<ArrowLeftIcon className="size-3.5 rtl:-scale-x-100" aria-hidden="true" />}
        onClick={leaveTo(recruitmentPath('interviews'))}
      >
        All interviews
      </ButtonLink>
      {session.guestToken && (
        <Btn
          variant="quiet"
          size="sm"
          icon={
            copied ? <CheckIcon className="size-3.5" /> : <ClipboardCopyIcon className="size-3.5" />
          }
          onClick={copy}
        >
          {copied ? 'Copied link' : 'Copy guest link'}
        </Btn>
      )}
      {canEdit && (
        <>
          <Btn
            variant="quiet"
            size="sm"
            loading={busy === 'link'}
            disabled={busy !== null && busy !== 'link'}
            icon={
              session.guestLinkEnabled ? (
                <Link2OffIcon className="size-3.5" />
              ) : (
                <Link2Icon className="size-3.5" />
              )
            }
            onClick={() =>
              void run(
                'link',
                () => setInterviewGuestLink(session.id, !session.guestLinkEnabled),
                session.guestLinkEnabled
                  ? 'Guest link off: guests are removed from the room'
                  : 'Guest link on',
              )
            }
          >
            {session.guestLinkEnabled ? 'Disable link' : 'Enable link'}
          </Btn>
          <Btn
            variant="quiet"
            size="sm"
            loading={busy === 'rotate'}
            disabled={busy !== null && busy !== 'rotate'}
            icon={<RefreshCwIcon className="size-3.5" />}
            onClick={() => setConfirmRotate(true)}
          >
            Rotate link
          </Btn>
          <Btn
            variant="quiet"
            size="sm"
            loading={busy === 'lock'}
            disabled={busy !== null && busy !== 'lock'}
            icon={
              session.canvasLocked ? (
                <UnlockIcon className="size-3.5" />
              ) : (
                <LockIcon className="size-3.5" />
              )
            }
            onClick={() =>
              void run(
                'lock',
                () => updateInterviewSession(session.id, { canvas_locked: !session.canvasLocked }),
                session.canvasLocked
                  ? 'Canvas unlocked: the candidate can edit'
                  : 'Canvas locked: the candidate can only read',
              )
            }
          >
            {session.canvasLocked ? 'Unlock canvas' : 'Lock canvas'}
          </Btn>
          <Btn
            variant={live ? 'ghost' : 'primary'}
            size="sm"
            loading={busy === 'status'}
            disabled={busy !== null && busy !== 'status'}
            onClick={() =>
              void run(
                'status',
                () => (live ? endInterviewSession(session.id) : reopenInterviewSession(session.id)),
                live ? 'Interview ended' : 'Interview reopened',
              )
            }
          >
            {live ? 'End interview' : 'Reopen interview'}
          </Btn>
          <ConfirmDialog
            open={confirmRotate}
            title="Rotate the guest link?"
            body="The candidate's current link stops working at once. Copy the new link and send it to them."
            confirmLabel="Rotate link"
            tone="primary"
            busy={busy === 'rotate'}
            onClose={() => setConfirmRotate(false)}
            onConfirm={() =>
              void run(
                'rotate',
                () => rotateInterviewToken(session.id),
                'Guest link rotated: the previous link no longer works',
              ).finally(() => setConfirmRotate(false))
            }
          />
        </>
      )}
    </>
  );
}

const SOCKET_LABEL: Readonly<Record<RoomSocketState, string>> = {
  connected: 'Realtime synced',
  connecting: 'Connecting…',
  offline: 'Snapshot mode',
};

/** The room's live state in one row: status, realtime link, guest link, lock, and who is in. */
export function RoomStatus({
  session,
  socket,
  peers,
}: {
  readonly session: InterviewSession;
  readonly socket: RoomSocketState;
  readonly peers: readonly RoomPeer[];
}) {
  return (
    <div
      className="flex flex-wrap items-center gap-[var(--erp-gap,0.5rem)] rounded-[var(--radius)] border border-edge bg-panel px-3 py-2"
      role="status"
      aria-live="polite"
    >
      <SessionStatusChip live={isLiveSession(session)} />
      <Chip
        tone={socket === 'connected' ? 'good' : 'muted'}
        icon={
          socket === 'connected' ? (
            <WifiIcon className="size-3" />
          ) : (
            <WifiOffIcon className="size-3" />
          )
        }
      >
        {SOCKET_LABEL[socket]}
      </Chip>
      <Chip tone={session.guestLinkEnabled ? 'accent' : 'muted'} icon={null}>
        Guest link: {session.guestLinkEnabled ? 'On' : 'Off'}
      </Chip>
      {session.canvasLocked && (
        <Chip tone="warn" icon={<LockIcon className="size-3" />}>
          Candidate read-only
        </Chip>
      )}
      <span
        className={cn(
          chromeText.xs,
          'inline-flex min-w-0 items-center gap-1.5 text-ink3 sm:ms-auto',
        )}
      >
        <UsersIcon className="size-3.5 shrink-0" aria-hidden="true" />
        <span className="min-w-0 break-words">
          {peers.length > 0
            ? `${formatCount(peers.length)} in room (${formatList(peers.map((p) => p.name))})`
            : 'Waiting for candidate'}
        </span>
      </span>
    </div>
  );
}
