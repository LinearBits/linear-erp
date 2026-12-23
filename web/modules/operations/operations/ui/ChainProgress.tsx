import { CheckIcon, Clock3Icon, SirenIcon, XIcon } from 'lucide-react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { formatDateTime } from '@erp/kit/format';
import { ToneDot } from '@erp/components/ToneDot';
import { STAGE_TONES, dueText, type ChainProgress as Progress } from '../lib/approvalChain';

const STATE_LABEL = {
  done: 'Approved',
  current: 'Waiting',
  waiting: 'Not reached',
  rejected: 'Rejected',
  cancelled: 'Withdrawn',
} as const;

/**
 * A request's way through its approval chain: one step per stage with who
 * decides it, approvals so far against those needed, and the current stage's
 * time limit. Read-only; the decisions happen on the card around it.
 */
export function ChainProgress({
  progress,
  now,
  compact = false,
}: {
  readonly progress: Progress;
  readonly now: Date;
  readonly compact?: boolean;
}) {
  return (
    <ol
      aria-label={progress.byChain ? `${progress.chainName}: stages` : 'Approval'}
      className="flex min-w-0 flex-wrap items-stretch gap-1"
    >
      {progress.stages.map((stage, i) => {
        const tone = STAGE_TONES[stage.state];
        const due = dueText(stage, now);
        const Icon =
          stage.state === 'done'
            ? CheckIcon
            : stage.state === 'rejected' || stage.state === 'cancelled'
              ? XIcon
              : null;
        return (
          <li
            key={stage.number}
            aria-current={stage.state === 'current' ? 'step' : undefined}
            className="flex min-w-0 items-center gap-1"
          >
            {i > 0 && (
              <span
                aria-hidden="true"
                className={cn(
                  'h-px w-3 shrink-0',
                  stage.state === 'waiting' ? 'bg-edge2' : 'bg-[var(--eh)]',
                )}
              />
            )}
            <span
              className={cn(
                'flex min-w-0 items-center gap-1.5 rounded-[var(--radius)] border px-2 py-1',
                stage.state === 'current'
                  ? 'border-[var(--eh-line)] bg-[var(--eh-soft)]'
                  : 'border-edge bg-panel',
                stage.overdue && 'border-bad',
              )}
            >
              {Icon ? (
                <span
                  aria-hidden="true"
                  data-tone={tone}
                  className={cn(
                    'grid size-4 shrink-0 place-items-center rounded-full',
                    stage.state === 'done'
                      ? 'bg-good text-[var(--good-contrast)]'
                      : 'bg-bad text-[var(--bad-contrast)]',
                  )}
                >
                  <Icon className="size-2.5" />
                </span>
              ) : (
                <ToneDot tone={tone} />
              )}
              <span className="min-w-0">
                <span className={cn(chromeText.xs, 'block truncate font-medium text-ink')}>
                  {stage.name}
                  <span className="sr-only">{`: ${STATE_LABEL[stage.state]}`}</span>
                </span>
                {!compact && (
                  <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                    {stage.approver}
                    {stage.required > 1 && ` · ${stage.approvals}/${stage.required}`}
                  </span>
                )}
              </span>
              {due && (
                <span
                  className={cn(
                    chromeText.xs,
                    'inline-flex shrink-0 items-center gap-0.5',
                    stage.overdue ? 'font-semibold text-bad' : 'text-ink3',
                  )}
                >
                  {stage.escalated ? (
                    <SirenIcon role="img" aria-label="Escalated" className="size-3" />
                  ) : (
                    <Clock3Icon aria-hidden="true" className="size-3" />
                  )}
                  <time dateTime={stage.dueAt} title={formatDateTime(stage.dueAt)}>
                    {due}
                  </time>
                </span>
              )}
            </span>
          </li>
        );
      })}
    </ol>
  );
}
