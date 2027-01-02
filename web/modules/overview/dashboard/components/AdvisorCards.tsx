import { Link } from 'react-router-dom';
import {
  AlertTriangleIcon,
  ArrowRightIcon,
  ChevronRightIcon,
  LandmarkIcon,
  LightbulbIcon,
  OctagonAlertIcon,
  PackageIcon,
  ReceiptIcon,
  UserRoundIcon,
  UsersIcon,
  type LucideIcon,
} from 'lucide-react';
import { Chip, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { hueForCategory, type PlatformCategory } from '@linearbits/sdk';
import type { useListCursor } from '@erp/components/pageKeys';
import type { AdvisorFinding, AdvisorSeverity } from '../lib/advisors';

export const SEVERITY_TONE: Readonly<Record<AdvisorSeverity, 'bad' | 'warn' | 'accent'>> = {
  critical: 'bad',
  warning: 'warn',
  info: 'accent',
};

const SEVERITY: Readonly<
  Record<
    AdvisorSeverity,
    { readonly label: string; readonly icon: LucideIcon; readonly bar: string }
  >
> = {
  critical: { label: 'Critical', icon: OctagonAlertIcon, bar: 'bg-bad' },
  warning: { label: 'Warning', icon: AlertTriangleIcon, bar: 'bg-warn' },
  info: { label: 'Suggestion', icon: LightbulbIcon, bar: 'bg-[var(--eh)]' },
};

const AREA_ICON: Partial<Record<PlatformCategory, LucideIcon>> = {
  Learning: LightbulbIcon,
  Career: UserRoundIcon,
  Sales: ReceiptIcon,
  Customers: UsersIcon,
  Finance: LandmarkIcon,
  People: UserRoundIcon,
  Operations: PackageIcon,
};

/** The keyboard cursor's marks on one finding: `data-active`, and the ref that keeps it on screen. */
type CursorRowProps = ReturnType<ReturnType<typeof useListCursor>['rowProps']>;

/** One finding as a card: what is wrong, how many, a few of the records, and where to fix it. */
export function AdvisorCard({
  finding,
  examples = true,
  cursor,
}: {
  readonly finding: AdvisorFinding;
  /** Lists a few of the records the finding names. */
  readonly examples?: boolean | undefined;
  /** The keyboard cursor's marks (`Enter` opens its fix while it is active). */
  readonly cursor?: CursorRowProps | undefined;
}) {
  const severity = SEVERITY[finding.severity];
  const AreaIcon = AREA_ICON[finding.area] ?? LightbulbIcon;
  return (
    <article
      {...cursor}
      data-erp-hue={hueForCategory(finding.area)}
      aria-label={`${severity.label}: ${finding.title}`}
      className="erp-card relative flex min-w-0 flex-col gap-2 overflow-hidden border py-3 ps-4 pe-3 data-[active=true]:ring-2 data-[active=true]:ring-[var(--eh)]"
    >
      <span aria-hidden="true" className={cn('absolute inset-y-0 start-0 w-1', severity.bar)} />
      <header className="flex min-w-0 items-start gap-2.5">
        <span aria-hidden="true" className="erp-chip size-8">
          <AreaIcon className="size-4" />
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-1.5">
            <Chip
              tone={SEVERITY_TONE[finding.severity]}
              icon={<severity.icon className="size-3" />}
            >
              {severity.label}
            </Chip>
            <span className={cn(chromeText.xs, 'text-ink3')}>{finding.area}</span>
          </div>
          <h2 className={cn(chromeText.sm, 'mt-1 font-semibold text-ink')}>{finding.title}</h2>
        </div>
        <span className="shrink-0 text-[length:var(--fs-xl)] leading-none font-semibold text-[var(--eh-ink)] tabular-nums">
          {finding.countLabel}
          <span className="sr-only"> affected</span>
        </span>
      </header>
      <p className={cn(chromeText.sm, 'text-ink2')}>{finding.description}</p>
      {examples && finding.samples.length > 0 && (
        <ul className="flex flex-col gap-0.5" aria-label="Examples">
          {finding.samples.map((sample) => (
            <li key={sample.id || sample.label}>
              <Link
                to={sample.to}
                className={cn(
                  focusRing,
                  'group flex min-w-0 items-center gap-2 rounded-[calc(var(--radius)-2px)] px-2 py-1 hover:bg-[var(--eh-soft)]',
                )}
              >
                <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink')}>
                  {sample.label}
                </span>
                <span className={cn(chromeText.xs, 'shrink-0 text-ink3')}>{sample.detail}</span>
                <ChevronRightIcon
                  aria-hidden="true"
                  className="size-3.5 shrink-0 text-ink3 group-hover:text-[var(--eh-ink)] rtl:-scale-x-100"
                />
              </Link>
            </li>
          ))}
        </ul>
      )}
      <footer className="mt-auto flex">
        <Link
          to={finding.link.to}
          className={cn(
            chromeText.sm,
            focusRing,
            'inline-flex items-center gap-1 rounded-[calc(var(--radius)-2px)] font-medium text-[var(--eh-ink)] hover:underline',
          )}
        >
          {finding.link.label}
          <ArrowRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
        </Link>
      </footer>
    </article>
  );
}

function AdvisorRow({
  finding,
  detailed,
  cursor,
}: {
  readonly finding: AdvisorFinding;
  readonly detailed: boolean;
  readonly cursor: CursorRowProps | undefined;
}) {
  return (
    <li
      {...cursor}
      data-erp-hue={hueForCategory(finding.area)}
      className="erp-cursor-row rounded-[calc(var(--radius)-2px)]"
    >
      <Link
        to={finding.link.to}
        className={cn(
          focusRing,
          'group flex min-w-0 items-center gap-2 rounded-[calc(var(--radius)-2px)] px-2 py-1.5 hover:bg-[var(--eh-soft)]',
        )}
      >
        <span
          aria-hidden="true"
          data-tone={SEVERITY_TONE[finding.severity]}
          className="erp-dot size-2 shrink-0 rounded-full"
        />
        <span className="sr-only">{SEVERITY[finding.severity].label}:</span>
        <span
          className={cn(
            chromeText.sm,
            'min-w-0 flex-1 text-ink',
            detailed ? 'truncate' : 'break-words',
          )}
        >
          {finding.title}
        </span>
        {detailed && (
          <>
            <span className={cn(chromeText.xs, 'hidden shrink-0 text-ink3 sm:inline')}>
              {finding.area}
            </span>
            <span
              className={cn(
                chromeText.sm,
                'erp-num min-w-[3ch] shrink-0 font-semibold text-[var(--eh-ink)]',
              )}
            >
              {finding.countLabel}
              <span className="sr-only"> affected</span>
            </span>
          </>
        )}
        <ChevronRightIcon
          aria-hidden="true"
          className="size-3.5 shrink-0 text-ink3 group-hover:text-[var(--eh-ink)] rtl:-scale-x-100"
        />
      </Link>
    </li>
  );
}

/**
 * Findings as one-line links: the dashboard widget's short form, or with
 * `detailed` the advisors list view, which adds each area and count.
 */
export function AdvisorRows({
  findings,
  detailed = false,
  rowProps,
}: {
  readonly findings: readonly AdvisorFinding[];
  readonly detailed?: boolean;
  /** The keyboard cursor's marks for a finding, by its id (`useListCursor`). */
  readonly rowProps?: ((id: string) => CursorRowProps) | undefined;
}) {
  return (
    <ul className="flex flex-col gap-0.5" aria-label={detailed ? 'Findings' : undefined}>
      {findings.map((finding) => (
        <AdvisorRow
          key={finding.id}
          finding={finding}
          detailed={detailed}
          cursor={rowProps?.(finding.id)}
        />
      ))}
    </ul>
  );
}
