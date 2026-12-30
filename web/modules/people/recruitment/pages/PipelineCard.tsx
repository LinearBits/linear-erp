import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { MailIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { dayShortLabel } from '@erp/kit/days';
import { CopyButton } from '@erp/components/CopyButton';
import { applicationLink } from '../lib/links';
import type { Application } from '../lib/pipeline';
import { LinearJobsBadge } from '../components/LinearJobsBadge';

/** One candidate on the pipeline board: name (to the record), opening, contact, and source. */
export function PipelineCard({
  app,
  opening,
  compact,
  interview,
}: {
  readonly app: Application;
  readonly opening: string;
  /** Leaves out the email and applied date. */
  readonly compact: boolean;
  readonly interview: ReactNode;
}) {
  return (
    <div className="flex min-w-0 flex-col gap-1">
      <Link
        to={applicationLink(app.id)}
        className={cn(
          chromeText.sm,
          focusRing,
          'truncate font-semibold text-ink hover:text-[var(--eh-ink)] hover:underline',
        )}
      >
        {app.candidate}
      </Link>
      <span className={cn(chromeText.xs, 'truncate text-ink2')}>{opening}</span>
      {!compact && app.email && (
        <span className={cn(chromeText.xs, 'flex min-w-0 items-center gap-1 text-ink3')}>
          <MailIcon aria-hidden="true" className="size-3 shrink-0" />
          <span className="truncate">{app.email}</span>
          <CopyButton value={app.email} label={`Copy email for ${app.candidate}`} />
        </span>
      )}
      {!compact && app.appliedDate && (
        <span className={cn(chromeText.xs, 'text-ink3')}>
          {`Applied ${dayShortLabel(app.appliedDate)}`}
        </span>
      )}
      {app.fromLinearJobs && <LinearJobsBadge href={app.jobsHref} />}
      {interview}
    </div>
  );
}
