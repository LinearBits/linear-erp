import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  BookOpenIcon,
  Building2Icon,
  GlobeIcon,
  HomeIcon,
  RefreshCwIcon,
  WrenchIcon,
} from 'lucide-react';
import { Btn, EmptyState, chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ERP_PATHS } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';

const PERSONAL_UTILITIES = [
  {
    to: '/erp/dev-tools',
    hue: 'teal',
    icon: WrenchIcon,
    title: 'Developer tools',
    description: 'Cron expression builder, epoch/timestamp converter, and UUID/GUID forge.',
  },
  {
    to: '/erp/docs',
    hue: 'slate',
    icon: BookOpenIcon,
    title: 'Docs library',
    description: 'Linear ERP documentation: its architecture and every backend module.',
  },
] as const;

/**
 * Empty state shown on `/erp/workspaces` when an account has no linked company
 * workspaces, no pending invitations, and self-service creation is off.
 */
export function NoWorkspacesEmptyState({
  onRetry,
}: {
  readonly onRetry?: (() => void) | undefined;
}) {
  return (
    <div className="mt-6 flex flex-col gap-5">
      <EmptyState
        className="py-10"
        icon={<Building2Icon />}
        title="No ERP workspace is linked to this account"
        hint="Ask a workspace owner to invite your LinearBits sign-in email. Meanwhile, personal utilities remain available on Home."
        action={
          <div className="flex flex-wrap items-center justify-center gap-2">
            <ButtonLink
              to={ERP_PATHS.workspace}
              variant="primary"
              icon={<HomeIcon className="size-3.5" />}
            >
              Back to Home
            </ButtonLink>
            {onRetry ? (
              <Btn variant="ghost" icon={<RefreshCwIcon className="size-3.5" />} onClick={onRetry}>
                Check again
              </Btn>
            ) : null}
            <ButtonLink
              to={ERP_PATHS.publicSite}
              variant="quiet"
              icon={<GlobeIcon className="size-3.5" />}
            >
              Explore Linear ERP
            </ButtonLink>
          </div>
        }
      />

      <section aria-labelledby="erp-personal-ready-heading" className="flex flex-col gap-2.5">
        <h2 id="erp-personal-ready-heading" className="heading-meta m-0 text-foreground-lighter">
          Available without a company workspace
        </h2>
        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2">
          {PERSONAL_UTILITIES.map(({ to, hue, icon: Icon, title, description }) => (
            <Link
              key={to}
              to={to}
              data-erp-hue={hue}
              className={cn(
                focusRing,
                'erp-card group flex h-full items-start gap-2.5 border p-3.5 transition-colors',
              )}
            >
              <span aria-hidden="true" className="erp-chip size-8 shrink-0">
                <Icon className="size-4" strokeWidth={1.6} />
              </span>
              <span className="min-w-0 flex-1">
                <span
                  className={cn(
                    chromeText.sm,
                    'flex items-center gap-1.5 font-medium text-foreground',
                  )}
                >
                  <span>{title}</span>
                  <ArrowRightIcon
                    aria-hidden="true"
                    className="ms-auto size-3.5 shrink-0 text-foreground-lighter opacity-60 transition-transform group-hover:translate-x-0.5 group-hover:text-[var(--eh-ink)] group-hover:opacity-100 rtl:-scale-x-100"
                  />
                </span>
                <span
                  className={cn(
                    chromeText.xs,
                    'mt-0.5 line-clamp-2 leading-[1.4] text-foreground-light',
                  )}
                >
                  {description}
                </span>
              </span>
            </Link>
          ))}
        </div>
      </section>
    </div>
  );
}
