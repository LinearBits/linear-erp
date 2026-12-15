import { Link } from 'react-router-dom';
import { ArrowRight, ArrowUpRight, Check, ChevronRight } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { ERP_PATHS } from '@erp/erpPaths';
import type { PublicCategoryKey } from './data/categories';
import { PUBLIC_MODULES, getModulesGroupedByCategory } from './data/modules';
import { PUBLIC_SOLUTIONS } from './data/solutions';
import { solutionIcon } from './PublicSiteFrame';

const moduleTints: Record<PublicCategoryKey, string> = {
  sell: 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300',
  operate: 'bg-sky-500/10 text-sky-700 dark:text-sky-300',
  finance: 'bg-violet-500/10 text-violet-700 dark:text-violet-300',
  people: 'bg-amber-500/10 text-amber-700 dark:text-amber-300',
  service: 'bg-pink-500/10 text-pink-700 dark:text-pink-300',
  platform: 'bg-teal-500/10 text-teal-700 dark:text-teal-300',
};

export function FeaturedModules() {
  const featured = PUBLIC_MODULES.filter((m) => m.featured);
  return (
    <section aria-labelledby="erp-featured" className="mx-auto max-w-7xl px-4 py-5 sm:px-6 sm:py-6">
      <header className="mb-3 flex flex-wrap items-center justify-between gap-x-3">
        <h2 id="erp-featured" className="text-lg font-bold tracking-tight sm:text-xl">
          Featured modules
        </h2>
        <Link
          to={ERP_PATHS.publicProduct}
          className={cn(
            chromeText.sm,
            focusRing,
            'inline-flex min-h-8 items-center gap-1.5 rounded-sm font-semibold text-accent hover:underline',
          )}
        >
          View all modules{' '}
          <ArrowRight aria-hidden="true" className="size-3.5 shrink-0 rtl:-scale-x-100" />
        </Link>
      </header>
      <div className="flex flex-wrap gap-2 sm:gap-3">
        {featured.map((mod) => {
          const Icon = mod.icon;
          return (
            <Link
              key={mod.id}
              to={`/erp/product/${mod.slug}`}
              className="erp-card group flex min-w-0 grow basis-full flex-col gap-2.5 border p-3 sm:basis-[30%] lg:basis-0 xl:p-4"
            >
              <div className="flex items-center gap-2.5 sm:flex-wrap">
                <span
                  className={cn(
                    'grid size-8 shrink-0 place-items-center rounded-lg',
                    moduleTints[mod.category],
                  )}
                >
                  <Icon className="size-[18px]" aria-hidden="true" />
                </span>
                <div className="sm:order-last sm:w-full">
                  <h3 className="text-[15px] leading-5 font-semibold text-ink group-hover:text-accent">
                    {mod.label}
                  </h3>
                  <p className={cn(chromeText.sm, 'text-ink2 sm:hidden')}>{mod.tagline}</p>
                </div>
                <ArrowUpRight
                  aria-hidden="true"
                  className="ms-auto size-4 shrink-0 text-ink3 group-hover:text-accent rtl:-scale-x-100"
                />
              </div>
              <ul className="hidden space-y-1 text-xs text-ink2 sm:block xl:text-[13px] xl:leading-[1.4]">
                {mod.highlights.slice(0, 3).map((h) => (
                  <li key={h} className="flex items-center gap-1.5">
                    <Check className="size-3 shrink-0 text-accent" aria-hidden="true" /> {h}
                  </li>
                ))}
              </ul>
            </Link>
          );
        })}
      </div>
    </section>
  );
}

export function IndustrySolutions() {
  return (
    <section
      aria-labelledby="erp-industries"
      className="border-y border-edge bg-accent/[0.04] py-5"
    >
      <div className="mx-auto max-w-7xl px-4 sm:px-6">
        <h2 id="erp-industries" className="text-lg font-bold tracking-tight sm:text-xl">
          Industry solutions
        </h2>
        <div className="mt-2 grid gap-x-5 gap-y-1 sm:grid-cols-2 lg:grid-cols-4">
          {PUBLIC_SOLUTIONS.map((sol) => {
            const Icon = solutionIcon(sol.slug);
            return (
              <Link
                key={sol.slug}
                to={`/erp/solutions/${sol.slug}`}
                className={cn(focusRing, 'group flex items-center gap-3 rounded-md py-2')}
              >
                <Icon className="size-5 shrink-0 text-accent" aria-hidden="true" />
                <div>
                  <h3 className="text-sm font-semibold group-hover:text-accent">{sol.title}</h3>
                  <p className={cn(chromeText.sm, 'mt-0.5 text-ink2')}>{sol.subtitle}</p>
                </div>
                <ChevronRight
                  aria-hidden="true"
                  className="ms-auto size-4 shrink-0 text-ink3 group-hover:text-accent rtl:-scale-x-100"
                />
              </Link>
            );
          })}
        </div>
      </div>
    </section>
  );
}

export function ApplicationDirectory() {
  const groups = getModulesGroupedByCategory();
  return (
    <section
      aria-labelledby="erp-directory"
      className="mx-auto max-w-7xl px-4 py-5 sm:px-6 sm:py-6"
    >
      <h2 id="erp-directory" className="text-lg font-bold tracking-tight sm:text-xl">
        Application directory
      </h2>
      <div className="mt-4 grid grid-cols-2 gap-4 sm:grid-cols-3 xl:grid-cols-6">
        {groups.map((group) => (
          <div key={group.key}>
            <h3
              className={cn(
                chromeText.xs,
                'border-b border-edge pb-2 font-semibold tracking-wider text-ink3 uppercase',
              )}
            >
              {group.label}
            </h3>
            <ul className="mt-1">
              {group.modules.map((mod) => {
                const Icon = mod.icon;
                return (
                  <li key={mod.id}>
                    <Link
                      to={`/erp/product/${mod.slug}`}
                      className={cn(
                        focusRing,
                        '-mx-1 flex min-h-10 items-center gap-2 rounded px-1 py-1 text-[13px] leading-4 font-medium hover:bg-panel2 hover:text-accent sm:min-h-8',
                      )}
                    >
                      <Icon className="size-3.5 shrink-0 text-ink3" aria-hidden="true" />
                      {mod.label}
                    </Link>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </div>
    </section>
  );
}
