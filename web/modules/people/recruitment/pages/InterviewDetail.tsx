import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { CheckIcon, ClipboardCopyIcon, ExternalLinkIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { formatCount, formatDecimal } from '@erp/kit/format';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { ButtonLink } from '@erp/components/ButtonLink';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpStack } from '@erp/components/PageKit';
import { getInterviewSession } from '../lib/data';
import { guestLinkActive, guestLinkLabel, isLiveSession, stampLabel } from '../lib/interviews';
import { applicationLink, interviewRoomLink } from '../lib/links';
import type { Application } from '../lib/pipeline';
import {
  MAX_SCORE,
  recommendationLabel,
  scorecardRevision,
  summarizeRubric,
} from '../lib/scorecard';
import { SessionStatusChip, useCopyGuestLink, useGuardedLink } from '../components/InterviewParts';
import { Scorecard } from '../components/Scorecard';

function CopyGuestLink({ token }: { readonly token: string }) {
  const { copied, copy } = useCopyGuestLink(token);
  return (
    <Btn
      variant="quiet"
      size="xs"
      icon={
        copied ? <CheckIcon className="size-3.5" /> : <ClipboardCopyIcon className="size-3.5" />
      }
      onClick={copy}
    >
      {copied ? 'Copied link' : 'Copy guest link'}
    </Btn>
  );
}

/** One room in full: its facts, the interviewer's notes, and the scorecard. */
export function InterviewDetail({
  id,
  candidate,
  canScore,
  onDirtyChange,
  guardLeave,
}: {
  readonly id: string;
  readonly candidate: Application | undefined;
  readonly canScore: boolean;
  /** Told whether the scorecard holds unsaved edits. */
  readonly onDirtyChange?: ((dirty: boolean) => void) | undefined;
  /** Runs `leave` once unsaved edits are dealt with (asks first while there are some). */
  readonly guardLeave?: ((leave: () => void) => void) | undefined;
}) {
  const leaveTo = useGuardedLink(guardLeave);
  const detail = useErpResource(`recruitment:interviews:detail:${id}`, (signal) =>
    getInterviewSession(id, signal),
  );
  if (detail.error && !detail.data) {
    return <LoadFailed what="this interview" error={detail.error} onRetry={detail.reload} />;
  }
  const s = detail.data;
  if (!s) {
    return (
      <ErpStack tight aria-hidden="true">
        <Skeleton className="h-5 w-40" />
        <Skeleton className="h-24 w-full" />
      </ErpStack>
    );
  }
  const summary = summarizeRubric(s.rubric);
  const rows: readonly (readonly [string, ReactNode])[] = [
    ['Status', <SessionStatusChip key="s" live={isLiveSession(s)} />],
    [
      'Candidate',
      s.jobApplicationId ? (
        <Link
          key="c"
          to={applicationLink(s.jobApplicationId)}
          onClick={leaveTo(applicationLink(s.jobApplicationId))}
          className={cn(focusRing, 'font-medium text-[var(--eh-ink)] hover:underline')}
        >
          {candidate?.candidate ?? 'Open application'}
        </Link>
      ) : (
        '—'
      ),
    ],
    ['Guest link', guestLinkLabel(isLiveSession(s) && s.guestLinkEnabled, s.guestLinkExpiresAt)],
    [
      'Recommendation',
      recommendationLabel(s.recommendation) || s.recommendation.replace(/_/g, ' ') || 'None yet',
    ],
    ['Questions', formatCount(s.questions)],
    [
      'Average score',
      summary.average === null
        ? 'Not scored'
        : `${formatDecimal(summary.average, 1)} of ${MAX_SCORE} (${formatCount(summary.scored)} scored)`,
    ],
    ['Created', stampLabel(s.createdAt)],
    ['Last change', stampLabel(s.updatedAt)],
    ...(s.endedAt ? [['Ended', stampLabel(s.endedAt)] as const] : []),
  ];
  return (
    <ErpStack>
      <div className="flex flex-wrap items-center gap-[var(--erp-gap,0.5rem)]" data-print="hide">
        <ButtonLink
          to={interviewRoomLink(s.id)}
          onClick={leaveTo(interviewRoomLink(s.id))}
          variant="primary"
          icon={<ExternalLinkIcon className="size-3.5" aria-hidden="true" />}
        >
          Open live room
        </ButtonLink>
        {s.guestToken && guestLinkActive(s) && <CopyGuestLink token={s.guestToken} />}
      </div>
      <dl className={cn(chromeText.sm, 'grid grid-cols-[auto_1fr] gap-x-4 gap-y-2')}>
        {rows.map(([label, value]) => (
          <div key={label} className="contents">
            <dt className="text-ink3">{label}</dt>
            <dd className="m-0 min-w-0 text-ink">{value}</dd>
          </div>
        ))}
      </dl>
      <section aria-label="Interviewer notes">
        <h3 className={cn(chromeText.xs, 'mb-1 font-semibold text-ink3 uppercase')}>Notes</h3>
        {s.notes.trim() ? (
          <p
            className={cn(
              chromeText.sm,
              'rounded-[var(--radius)] border border-edge bg-panel2 p-2.5 whitespace-pre-wrap text-ink',
            )}
          >
            {s.notes}
          </p>
        ) : (
          <p className={cn(chromeText.sm, 'text-ink3')}>No notes recorded in the room.</p>
        )}
      </section>
      <Scorecard
        key={`${s.id}:${scorecardRevision(s)}`}
        session={s}
        editable={canScore}
        onDirtyChange={onDirtyChange}
      />
    </ErpStack>
  );
}
