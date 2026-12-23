import { useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRightIcon, ArrowUpRightIcon, CheckIcon, ChevronRightIcon } from 'lucide-react';
import { cn } from '@/lib/utils/cn';
import { LandingSectionHeader } from '@/shell/landing/LandingPrimitives';
import { ERP_PATHS } from '@erp/erpPaths';
import { PUBLIC_CATEGORIES, type PublicCategoryKey } from './data/categories';
import { PUBLIC_MODULES } from './data/modules';
import { PUBLIC_SOLUTIONS } from './data/solutions';
import { solutionIcon } from './PublicSiteFrame';

export function ErpModuleExplorer() {
  const [category, setCategory] = useState<PublicCategoryKey | 'all'>('all');

  const visibleModules =
    category === 'all' ? PUBLIC_MODULES : PUBLIC_MODULES.filter((mod) => mod.category === category);

  return (
    <>
      <section aria-labelledby="erp-modules-heading" className="lb-band lb-band--surface">
        <div className="lb-landing__container space-y-5">
          <LandingSectionHeader
            titleId="erp-modules-heading"
            eyebrow="Open modular architecture"
            title={`All ${PUBLIC_MODULES.length} Linear ERP modules`}
            subtitle="Turn on only the suites you need—every module shares one ledger, one permissions model, and one database."
            action={
              <Link
                to={ERP_PATHS.publicProduct}
                className="inline-flex items-center gap-1 text-sm font-semibold text-accent hover:underline"
              >
                Full module catalog
                <ArrowRightIcon className="size-4" aria-hidden="true" />
              </Link>
            }
          />

          <div
            className="flex flex-wrap gap-1.5"
            role="group"
            aria-label="Filter modules by domain"
          >
            <button
              tabIndex={0}
              type="button"
              aria-pressed={category === 'all'}
              onClick={() => setCategory('all')}
              className={cn(
                'rounded-full border px-3 py-1 text-xs font-medium transition-colors',
                category === 'all'
                  ? 'border-border-brand bg-surface-100 font-semibold text-foreground'
                  : 'border-border-muted bg-studio text-foreground-light hover:text-foreground',
              )}
            >
              All ({PUBLIC_MODULES.length})
            </button>
            {PUBLIC_CATEGORIES.map((cat) => (
              <button
                tabIndex={0}
                key={cat.key}
                type="button"
                aria-pressed={category === cat.key}
                onClick={() => setCategory(cat.key)}
                className={cn(
                  'rounded-full border px-3 py-1 text-xs font-medium transition-colors',
                  category === cat.key
                    ? 'border-border-brand bg-surface-100 font-semibold text-foreground'
                    : 'border-border-muted bg-studio text-foreground-light hover:text-foreground',
                )}
              >
                {cat.label}
              </button>
            ))}
          </div>

          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {visibleModules.map((mod) => {
              const Icon = mod.icon;
              return (
                <Link
                  key={mod.id}
                  to={`/erp/product/${mod.slug}`}
                  className="lb-card lb-card--interactive group flex flex-col justify-between gap-2.5 p-4"
                >
                  <div className="space-y-1.5">
                    <div className="flex items-center justify-between gap-2">
                      <span className="inline-flex items-center gap-2">
                        <span className="grid size-8 place-items-center rounded-lg border border-border-default bg-surface-75 text-accent">
                          <Icon className="size-4" aria-hidden="true" />
                        </span>
                        <h3 className="text-sm font-semibold text-foreground group-hover:text-accent">
                          {mod.label}
                        </h3>
                      </span>
                      <ArrowUpRightIcon
                        className="size-3.5 shrink-0 text-foreground-lighter group-hover:text-accent"
                        aria-hidden="true"
                      />
                    </div>
                    <p className="text-xs leading-relaxed text-foreground-light">{mod.tagline}</p>
                  </div>
                  <ul className="flex flex-wrap gap-x-3 gap-y-1 border-t border-border-muted pt-2 text-[11px] text-foreground-light">
                    {mod.highlights.slice(0, 3).map((item) => (
                      <li key={item} className="inline-flex items-center gap-1">
                        <CheckIcon className="size-3 shrink-0 text-accent" aria-hidden="true" />
                        <span>{item}</span>
                      </li>
                    ))}
                  </ul>
                </Link>
              );
            })}
          </div>
        </div>
      </section>

      <section aria-labelledby="erp-industries-heading" className="lb-band">
        <div className="lb-landing__container">
          <LandingSectionHeader
            titleId="erp-industries-heading"
            eyebrow="Industry playbooks"
            title="Industry solutions"
            subtitle="Pre-wired module combinations for retail chains, wholesale warehouses, multi-location groups, and service teams."
          />
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {PUBLIC_SOLUTIONS.map((sol) => {
              const Icon = solutionIcon(sol.slug);
              return (
                <Link
                  key={sol.slug}
                  to={`/erp/solutions/${sol.slug}`}
                  className="lb-card lb-card--interactive group flex items-start gap-3 p-4"
                >
                  <span className="grid size-9 shrink-0 place-items-center rounded-lg border border-border-default bg-surface-75 text-accent">
                    <Icon className="size-4" aria-hidden="true" />
                  </span>
                  <div className="min-w-0 flex-1">
                    <h3 className="text-sm font-semibold text-foreground group-hover:text-accent">
                      {sol.title}
                    </h3>
                    <p className="mt-1 text-xs leading-relaxed text-foreground-light">
                      {sol.subtitle}
                    </p>
                  </div>
                  <ChevronRightIcon
                    className="mt-0.5 size-4 shrink-0 text-foreground-lighter group-hover:text-accent"
                    aria-hidden="true"
                  />
                </Link>
              );
            })}
          </div>
        </div>
      </section>
    </>
  );
}
