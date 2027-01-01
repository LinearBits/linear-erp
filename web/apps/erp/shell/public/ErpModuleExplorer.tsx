import { useState } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  ArrowUpRightIcon,
  CheckIcon,
  ChevronRightIcon,
  CompassIcon,
} from 'lucide-react';
import { cn } from '@/lib/utils/cn';
import { LandingSectionHeader } from '@/shell/landing/LandingPrimitives';
import { ERP_PATHS } from '@erp/erpPaths';
import { PUBLIC_CATEGORIES, getCategoryIconTint, type PublicCategoryKey } from './data/categories';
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
            eyebrow="Modular architecture"
            title={`All ${PUBLIC_MODULES.length} Linear ERP module groups`}
            subtitle="Turn on only the suites you need—19 curated product areas covering 43 workspace apps on one ledger, one permissions model, and one database."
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
                'rounded-full border px-3 py-1.5 text-xs font-medium transition-colors',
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
                  'rounded-full border px-3 py-1.5 text-xs font-medium transition-colors',
                  category === cat.key
                    ? 'border-border-brand bg-surface-100 font-semibold text-foreground'
                    : 'border-border-muted bg-studio text-foreground-light hover:text-foreground',
                )}
              >
                {cat.label}
              </button>
            ))}
          </div>

          <div className="erp-module-grid">
            {visibleModules.map((mod) => {
              const Icon = mod.icon;
              return (
                <Link
                  key={mod.id}
                  to={`/erp/product/${mod.slug}`}
                  className="lb-card lb-card--interactive group flex h-full flex-col justify-between gap-2.5 p-3.5"
                >
                  <div className="space-y-1.5">
                    <div className="flex items-center justify-between gap-2">
                      <span className="inline-flex min-w-0 items-center gap-2">
                        <span
                          className={cn(
                            'grid size-7 shrink-0 place-items-center rounded-md border',
                            getCategoryIconTint(mod.category),
                          )}
                        >
                          <Icon className="size-3.5" aria-hidden="true" />
                        </span>
                        <h3 className="truncate text-sm font-semibold text-foreground group-hover:text-accent">
                          {mod.label}
                        </h3>
                      </span>
                      <ArrowUpRightIcon
                        className="size-3.5 shrink-0 text-foreground-lighter group-hover:text-accent"
                        aria-hidden="true"
                      />
                    </div>
                    <p className="line-clamp-2 text-xs leading-relaxed text-foreground-light">
                      {mod.tagline}
                    </p>
                  </div>
                  <ul className="space-y-1 border-t border-border-muted pt-2 text-xs text-foreground-light">
                    {mod.highlights.slice(0, 2).map((item) => (
                      <li key={item} className="flex items-center gap-1.5 truncate">
                        <CheckIcon className="size-3 shrink-0 text-accent" aria-hidden="true" />
                        <span className="truncate">{item}</span>
                      </li>
                    ))}
                  </ul>
                </Link>
              );
            })}

            {category === 'all' && (
              <Link
                to={ERP_PATHS.publicProduct}
                className="lb-card lb-card--interactive group flex flex-col justify-between gap-2.5 border-border-brand bg-surface-75 p-3.5"
              >
                <div className="space-y-1.5">
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-2">
                      <span className="lb-tint-icon--amber grid size-7 shrink-0 place-items-center rounded-md border">
                        <CompassIcon className="size-3.5" aria-hidden="true" />
                      </span>
                      <h3 className="text-sm font-semibold text-foreground group-hover:text-accent">
                        Full catalog &amp; specs
                      </h3>
                    </span>
                    <ArrowRightIcon
                      className="size-3.5 shrink-0 text-accent transition-transform group-hover:translate-x-0.5"
                      aria-hidden="true"
                    />
                  </div>
                  <p className="text-xs leading-relaxed text-foreground-light">
                    Search every module, workflow, and API schema
                  </p>
                </div>
                <ul className="space-y-1 border-t border-border-muted pt-2 text-xs text-foreground-light">
                  <li className="flex items-center gap-1.5 truncate">
                    <CheckIcon className="size-3 shrink-0 text-accent" aria-hidden="true" />
                    <span className="truncate">All 19 module groups &amp; feature specs</span>
                  </li>
                  <li className="flex items-center gap-1.5 truncate font-semibold text-accent">
                    <ArrowRightIcon className="size-3 shrink-0" aria-hidden="true" />
                    <span className="truncate">Open full catalog</span>
                  </li>
                </ul>
              </Link>
            )}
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
          <div className="grid gap-3.5 sm:grid-cols-2 lg:grid-cols-4">
            {PUBLIC_SOLUTIONS.map((sol) => {
              const Icon = solutionIcon(sol.slug);
              return (
                <Link
                  key={sol.slug}
                  to={`/erp/solutions/${sol.slug}`}
                  className="lb-card lb-card--interactive group flex flex-col justify-between gap-3 p-4"
                >
                  <div className="flex items-start gap-3">
                    <span className="lb-tint-icon--amber grid size-9 shrink-0 place-items-center rounded-lg border">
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
                  </div>
                  <ul className="space-y-1 border-t border-border-muted pt-2.5 text-xs text-foreground-light">
                    {sol.highlights.slice(0, 2).map((tag) => (
                      <li key={tag} className="flex items-center gap-1.5 truncate">
                        <CheckIcon className="size-3 shrink-0 text-accent" aria-hidden="true" />
                        <span className="truncate">{tag}</span>
                      </li>
                    ))}
                  </ul>
                </Link>
              );
            })}
          </div>
        </div>
      </section>
    </>
  );
}
