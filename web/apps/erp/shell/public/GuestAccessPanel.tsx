import { type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { LayersIcon, type LucideIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ERP_PATHS } from '@erp/erpPaths';
import { PublicSiteFrame } from './PublicSiteFrame';

export function GuestAccessPanel({
  icon: Icon,
  label,
  title,
  wide = false,
  children,
}: {
  readonly icon: LucideIcon;
  readonly label: string;
  readonly title: string;
  readonly wide?: boolean;
  readonly children: ReactNode;
}) {
  return (
    <PublicSiteFrame showHeader={false}>
      <div
        className={cn(
          'mx-auto w-full min-w-0 px-3 py-5 sm:px-6 sm:py-10',
          wide ? 'max-w-2xl' : 'max-w-lg',
        )}
      >
        <Link
          className={cn(
            focusRing,
            'mb-3 inline-flex min-h-10 items-center gap-2 rounded-md text-sm font-semibold text-ink',
          )}
          to={ERP_PATHS.home}
        >
          <span className="grid size-7 place-items-center rounded-md bg-accent/10 text-accent">
            <LayersIcon className="size-4" aria-hidden="true" />
          </span>
          Linear ERP
        </Link>
        <section className="min-w-0 rounded-[var(--radius)] border border-edge bg-panel px-4 pb-4 wrap-anywhere sm:px-6 sm:pb-6">
          <header className="border-b border-edge py-4 sm:py-5">
            <p
              className={cn(
                chromeText.xs,
                'mb-1.5 flex items-center gap-1.5 font-medium text-ink2',
              )}
            >
              <Icon className="size-3.5 shrink-0 text-accent" aria-hidden="true" />
              {label}
            </p>
            <h1 className="text-xl leading-tight font-semibold tracking-tight text-ink sm:text-2xl">
              {title}
            </h1>
          </header>
          {children}
        </section>
      </div>
    </PublicSiteFrame>
  );
}
