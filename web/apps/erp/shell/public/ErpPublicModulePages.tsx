import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, Navigate, useLocation, useParams } from 'react-router-dom';
import { ArrowRightIcon, CheckIcon, ChevronRightIcon, SearchIcon } from 'lucide-react';
import { Button, Chip, cn, EmptyState, TextInput } from '@linearbits/sdk/ui';
import { openAuthDialog } from '@/platform/session/authDialogStore';
import { ERP_PATHS, erpModulePath } from '@erp/erpPaths';
import {
  PUBLIC_CATEGORIES,
  getCategoryIconTint,
  getCategoryLabel,
  type PublicCategoryKey,
} from './data/categories';
import { getFeatureBySlug, getFeaturesForModule } from './data/features';
import {
  PUBLIC_MODULES,
  getModuleById,
  getModuleBySlug,
  getModulesGroupedByCategory,
  getRelatedModules,
} from './data/modules';
import {
  DemoRequestPanel,
  PublicSiteFrame,
  useErpPageTitle,
  useErpSignedIn,
} from './PublicSiteFrame';
import './erp-public-site.css';

export function PublicProductOverviewPage() {
  useErpPageTitle('Modules · Linear ERP');
  const { signedIn, loading } = useErpSignedIn();
  const searchRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState<PublicCategoryKey | 'all'>('all');

  const groups = useMemo(() => {
    const q = query.trim().toLowerCase();
    return getModulesGroupedByCategory()
      .filter((group) => category === 'all' || group.key === category)
      .map((group) => ({
        ...group,
        modules: group.modules.filter((mod) => {
          if (!q) return true;
          const features = getFeaturesForModule(mod.id);
          return (
            mod.label.toLowerCase().includes(q) ||
            mod.tagline.toLowerCase().includes(q) ||
            mod.description.toLowerCase().includes(q) ||
            mod.highlights.some((h) => h.toLowerCase().includes(q)) ||
            features.some((f) => f.title.toLowerCase().includes(q))
          );
        }),
      }))
      .filter((group) => group.modules.length > 0);
  }, [query, category]);

  return (
    <PublicSiteFrame
      level={3}
      crumbs={[
        { label: 'LinearBits', href: '/company' },
        { label: 'Linear ERP', href: ERP_PATHS.publicSite },
        { label: 'Modules' },
      ]}
    >
      <div className="erp-site">
        <section className="erp-band erp-band--tight" aria-labelledby="erp-catalog-title">
          <div className="lb-landing__container space-y-6">
            <div className="flex flex-wrap items-end justify-between gap-4">
              <div className="max-w-2xl">
                <h1 id="erp-catalog-title" className="erp-page-title">
                  All {PUBLIC_MODULES.length} Linear ERP modules
                </h1>
                <p className="erp-section-sub">
                  Enable one domain or connect all six. Every module shares one ledger, one
                  inventory model, and one permissions system.
                </p>
              </div>
              <label className="relative w-full sm:w-72">
                <span className="sr-only">Search modules and capabilities</span>
                <SearchIcon
                  aria-hidden="true"
                  className="pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-foreground-lighter"
                />
                <TextInput
                  ref={searchRef}
                  id="erp-module-search"
                  name="module-search"
                  type="search"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Search modules or capabilities…"
                  className="ps-8"
                />
              </label>
            </div>

            <div className="flex flex-wrap gap-1.5" role="group" aria-label="Module domains">
              <button
                tabIndex={0}
                type="button"
                aria-pressed={category === 'all'}
                onClick={() => setCategory('all')}
                className={cn('erp-filter-pill', category === 'all' && 'is-active')}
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
                  className={cn('erp-filter-pill', category === cat.key && 'is-active')}
                >
                  {cat.label}
                </button>
              ))}
            </div>

            {groups.length === 0 ? (
              <div className="lb-card p-6" role="status">
                <EmptyState
                  title="No matching modules"
                  hint="Try another keyword or clear your domain filter."
                  action={
                    <Button
                      type="button"
                      onClick={() => {
                        setQuery('');
                        setCategory('all');
                        searchRef.current?.focus();
                      }}
                    >
                      Clear filters
                    </Button>
                  }
                />
              </div>
            ) : (
              <div className="space-y-8">
                {groups.map((group) => (
                  <section key={group.key} className="space-y-3">
                    <div className="flex flex-wrap items-baseline justify-between gap-2 border-b border-border-muted pb-2">
                      <h2 className="text-base font-semibold text-foreground">{group.label}</h2>
                      <p className="text-xs text-foreground-light">{group.blurb}</p>
                    </div>
                    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                      {group.modules.map((mod) => {
                        const Icon = mod.icon;
                        const featureCount = getFeaturesForModule(mod.id).length;
                        return (
                          <Link
                            key={mod.id}
                            to={`/erp/product/${mod.slug}`}
                            className="lb-card lb-card--interactive group flex h-full flex-col justify-between gap-3 p-4"
                          >
                            <div className="flex items-start gap-3">
                              <span
                                className={cn(
                                  'grid size-8 shrink-0 place-items-center rounded-lg border',
                                  getCategoryIconTint(mod.category),
                                )}
                              >
                                <Icon className="size-4" aria-hidden="true" />
                              </span>
                              <div className="min-w-0 flex-1">
                                <div className="flex items-center justify-between gap-2">
                                  <h3 className="text-sm font-semibold text-foreground group-hover:text-accent">
                                    {mod.label}
                                  </h3>
                                  <ChevronRightIcon
                                    className="size-4 shrink-0 text-foreground-lighter transition-transform group-hover:translate-x-0.5 group-hover:text-accent"
                                    aria-hidden="true"
                                  />
                                </div>
                                <p className="mt-1 text-xs leading-relaxed text-foreground-light">
                                  {mod.tagline}
                                </p>
                              </div>
                            </div>
                            {featureCount > 0 && (
                              <p className="m-0 border-t border-border-muted pt-2.5 text-xs font-medium text-foreground-lighter">
                                {featureCount} {featureCount === 1 ? 'capability' : 'capabilities'}
                              </p>
                            )}
                          </Link>
                        );
                      })}
                    </div>
                  </section>
                ))}
              </div>
            )}
          </div>
        </section>

        {!loading && !signedIn && (
          <section className="erp-band erp-band--tight erp-band--surface">
            <div className="lb-landing__container">
              <DemoRequestPanel heading="See Linear ERP modules in action" compact />
            </div>
          </section>
        )}
      </div>
    </PublicSiteFrame>
  );
}

export function PublicModulePage() {
  const { slug = '' } = useParams();
  const location = useLocation();
  const mod = getModuleBySlug(slug);
  const { signedIn, loading } = useErpSignedIn();
  useErpPageTitle(mod ? `${mod.label} · Linear ERP` : 'Module not found · Linear ERP');

  const activeFeatureAnchor = location.hash.startsWith('#feature-')
    ? location.hash.slice('#feature-'.length)
    : null;

  useEffect(() => {
    if (!activeFeatureAnchor || typeof document === 'undefined') return;
    document.getElementById(`feature-${activeFeatureAnchor}`)?.scrollIntoView({ block: 'center' });
  }, [activeFeatureAnchor, slug]);

  if (!mod) {
    return (
      <PublicSiteFrame
        level={3}
        crumbs={[
          { label: 'LinearBits', href: '/company' },
          { label: 'Linear ERP', href: ERP_PATHS.publicSite },
          { label: 'Modules', href: ERP_PATHS.publicProduct },
          { label: 'Not found' },
        ]}
      >
        <div className="lb-landing__container py-16">
          <EmptyState
            title="Module not found"
            hint={`No module matches "${slug}".`}
            action={
              <Link
                to={ERP_PATHS.publicProduct}
                className="text-sm font-medium text-accent hover:underline"
              >
                Browse all modules
              </Link>
            }
          />
        </div>
      </PublicSiteFrame>
    );
  }

  const Icon = mod.icon;
  const related = getRelatedModules(mod.id);
  const features = getFeaturesForModule(mod.id);
  const domainLabel = getCategoryLabel(mod.category);

  return (
    <PublicSiteFrame
      level={3}
      crumbs={[
        { label: 'LinearBits', href: '/company' },
        { label: 'Linear ERP', href: ERP_PATHS.publicSite },
        { label: 'Modules', href: ERP_PATHS.publicProduct },
        { label: mod.label },
      ]}
    >
      <div className="erp-site">
        <section className="erp-band erp-band--tight" aria-labelledby="erp-module-title">
          <div className="lb-landing__container space-y-8">
            <div className="flex flex-wrap items-start justify-between gap-4">
              <div className="max-w-2xl space-y-2.5">
                <div className="flex items-center gap-3">
                  <span
                    className={cn(
                      'grid size-10 shrink-0 place-items-center rounded-xl border',
                      getCategoryIconTint(mod.category),
                    )}
                  >
                    <Icon className="size-5" aria-hidden="true" />
                  </span>
                  <div>
                    {domainLabel !== mod.label && (
                      <p className="m-0 text-xs font-medium text-foreground-lighter">
                        {domainLabel}
                      </p>
                    )}
                    <h1 id="erp-module-title" className="erp-page-title">
                      {mod.label}
                    </h1>
                  </div>
                </div>
                <p className="text-base font-medium text-foreground">{mod.tagline}</p>
                <p className="text-sm leading-relaxed text-foreground-light">{mod.description}</p>
              </div>

              {!loading && (
                <div className="flex flex-wrap items-center gap-2">
                  {signedIn ? (
                    <Link to={erpModulePath(mod.id)} className="lb-btn lb-btn--primary lb-btn--sm">
                      <span>Open {mod.label}</span>
                      <ArrowRightIcon className="size-3.5" aria-hidden="true" />
                    </Link>
                  ) : (
                    <>
                      <button
                        tabIndex={0}
                        type="button"
                        onClick={() =>
                          openAuthDialog({ tab: 'login', source: `erp-module-${mod.id}` })
                        }
                        className="lb-btn lb-btn--primary lb-btn--sm"
                      >
                        <span>Sign in to open {mod.label}</span>
                        <ArrowRightIcon className="size-3.5" aria-hidden="true" />
                      </button>
                      <Link
                        to={ERP_PATHS.publicPricing}
                        className="lb-btn lb-btn--ghost lb-btn--sm"
                      >
                        Compare pricing
                      </Link>
                    </>
                  )}
                </div>
              )}
            </div>

            <div className="grid gap-4 md:grid-cols-2">
              {mod.sections.map((sec) => (
                <section key={sec.title} className="lb-card p-5">
                  <h2 className="text-base font-semibold text-foreground">{sec.title}</h2>
                  <p className="mt-1 text-sm text-foreground-light">{sec.description}</p>
                  <ul className="mt-3 space-y-1.5 text-sm text-foreground-light">
                    {sec.bullets.map((b) => (
                      <li key={b} className="flex items-start gap-2">
                        <CheckIcon
                          className="mt-1 size-3.5 shrink-0 text-accent"
                          aria-hidden="true"
                        />
                        <span>{b}</span>
                      </li>
                    ))}
                  </ul>
                </section>
              ))}
            </div>

            {features.length > 0 && (
              <section aria-labelledby="erp-module-capabilities" className="space-y-4">
                <div className="border-b border-border-muted pb-2.5">
                  <h2
                    id="erp-module-capabilities"
                    className="text-lg font-semibold text-foreground"
                  >
                    Included capabilities
                  </h2>
                  <p className="mt-0.5 text-xs text-foreground-light">
                    Every capability connects directly to the shared Linear ERP ledger and inventory
                    model.
                  </p>
                </div>
                <div className="erp-capability-list">
                  {features.map((feat) => {
                    const FeatIcon = feat.icon;
                    const isHighlighted = activeFeatureAnchor === feat.slug;
                    return (
                      <article
                        key={feat.slug}
                        id={`feature-${feat.slug}`}
                        className={cn(
                          'erp-capability-item scroll-mt-24',
                          isHighlighted && 'is-highlighted',
                        )}
                      >
                        <span className="mt-0.5 grid size-8 shrink-0 place-items-center rounded-lg border border-border-default bg-surface-75 text-accent">
                          <FeatIcon className="size-4" aria-hidden="true" />
                        </span>
                        <div className="min-w-0 flex-1">
                          <div className="flex items-center gap-2">
                            <h3 className="text-sm font-semibold text-foreground">{feat.title}</h3>
                            {feat.stage !== 'ga' && (
                              <Chip tone="warn">{feat.stage === 'beta' ? 'Beta' : 'Planned'}</Chip>
                            )}
                          </div>
                          <p className="mt-1 text-xs leading-relaxed text-foreground-light">
                            {feat.summary}
                          </p>
                        </div>
                      </article>
                    );
                  })}
                </div>
              </section>
            )}

            {related.length > 0 && (
              <section className="space-y-3 border-t border-border-muted pt-6">
                <h2 className="text-base font-semibold text-foreground">Connected modules</h2>
                <div className="grid gap-3 sm:grid-cols-3">
                  {related.map((rel) => {
                    const RelIcon = rel.icon;
                    return (
                      <Link
                        key={rel.id}
                        to={`/erp/product/${rel.slug}`}
                        className="lb-card lb-card--interactive flex items-center gap-2.5 p-3.5"
                      >
                        <RelIcon className="size-4 shrink-0 text-accent" aria-hidden="true" />
                        <div className="min-w-0 flex-1">
                          <div className="truncate text-sm font-semibold text-foreground">
                            {rel.label}
                          </div>
                          <div className="truncate text-xs text-foreground-light">
                            {rel.tagline}
                          </div>
                        </div>
                        <ChevronRightIcon
                          className="size-4 shrink-0 text-foreground-lighter"
                          aria-hidden="true"
                        />
                      </Link>
                    );
                  })}
                </div>
              </section>
            )}
          </div>
        </section>

        {!loading && !signedIn && (
          <section className="erp-band erp-band--tight erp-band--surface">
            <div className="lb-landing__container">
              <DemoRequestPanel heading={`See ${mod.label} in action`} compact />
            </div>
          </section>
        )}
      </div>
    </PublicSiteFrame>
  );
}

/**
 * Legacy `/erp/features/:slug` URLs redirect cleanly to the owning Level 3 module page
 * and jump directly to that capability anchor.
 */
export function ErpFeatureRedirect() {
  const { slug = '' } = useParams();
  const feature = getFeatureBySlug(slug);
  const owningModuleId = feature?.modules[0];
  const owningModule = owningModuleId ? getModuleById(owningModuleId) : undefined;
  const target =
    feature && owningModule
      ? `/erp/product/${owningModule.slug}#feature-${feature.slug}`
      : ERP_PATHS.publicProduct;
  return <Navigate to={target} replace />;
}
