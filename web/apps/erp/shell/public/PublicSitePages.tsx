import { useMemo, useRef, useState, type MouseEvent } from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';
import { ArrowLeft, ArrowRight, Check, Search, Sparkles } from 'lucide-react';
import { Button, Chip, chromeText, cn, EmptyState, focusRing, TextInput } from '@linearbits/sdk/ui';
import { pageTitle, useDocumentTitle } from '@/hooks/useDocumentTitle';
import { ERP_PATHS } from '@erp/erpPaths';
import { usePadAccountId } from '@erp/hooks/useErpWorkspaces';
import { openAuthDialog } from '@/platform/session/authDialogStore';
import { useJobsAccess } from '@/hooks/useJobsAccess';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { ProductHero } from '@/components/shared/product-layers/ProductHero';
import { ProductLayers } from '@/components/shared/product-layers/ProductLayers';
import { useFeatureFlag } from '@/platform/config/useSiteConfigFeatures';
import { PUBLIC_CATEGORIES, getCategoryLabel, type PublicCategoryKey } from './data/categories';
import {
  PUBLIC_FEATURES,
  getAdjacentFeatures,
  getFeatureBySlug,
  getRelatedFeatures,
} from './data/features';
import {
  PUBLIC_MODULES,
  getModuleById,
  getModuleBySlug,
  getModulesGroupedByCategory,
  getRelatedModules,
} from './data/modules';
import { PRICING_COMPARISON_ROWS, PRICING_FAQ, PRICING_TIERS } from './data/pricing';
import { PUBLIC_SOLUTIONS, getSolutionBySlug } from './data/solutions';
import { DemoRequestPanel, PublicSiteFrame, usePublicWorkspaceAction } from './PublicSiteFrame';

/* ── Home (`/site`, `/welcome`) ─────────────────────────────────────────── */

/**
 * The layered strata links stay client-side on a plain click: ERP paths through
 * the router, other apps (Learn, Jobs) through the shell.
 */
function useLayerNavigate(): (href: string, event: MouseEvent<HTMLAnchorElement>) => void {
  const navigate = useNavigate();
  return (href, event) => {
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0)
      return;
    event.preventDefault();
    if (href.startsWith('/erp/')) navigate(href);
    else navigateToAppUrl(href);
  };
}

/** Jobs opens for this viewer exactly when its route would (`jobs` flag + audience). */
function useCanOpenJobs(): boolean {
  const jobsOn = useFeatureFlag('jobs');
  const audience = useJobsAccess();
  return jobsOn && audience;
}

export function PublicHomePage({ embedded = false }: { readonly embedded?: boolean | undefined }) {
  useDocumentTitle(pageTitle('Linear ERP — Business operations on one system'), {
    enabled: !embedded,
  });
  const featured = PUBLIC_MODULES.filter((m) => m.featured);
  const groups = getModulesGroupedByCategory();
  const canOpenJobs = useCanOpenJobs();
  const onLayerLink = useLayerNavigate();
  const account = usePadAccountId();
  const action = usePublicWorkspaceAction();

  return (
    <PublicSiteFrame showHeader={!embedded}>
      <ProductHero
        eyebrow={
          <>
            <Sparkles aria-hidden="true" />
            <span>Linear ERP · the run-it layer of LinearBits</span>
          </>
        }
        title={
          <>
            Run the business from <span className="lbx-accent">one system</span>.
          </>
        }
        lede="Point of sale, inventory, purchasing, finance, and people share one ledger, one catalog, and one permissions model — on the same LinearBits account you already use."
        actions={
          <>
            {account.id ? (
              <Link to={ERP_PATHS.workspace} className="lbx-btn lbx-btn--primary">
                Open workspace <ArrowRight aria-hidden="true" className="rtl:-scale-x-100" />
              </Link>
            ) : (
              <button
                type="button"
                onClick={() => openAuthDialog({ tab: 'login', source: 'erp-home-hero' })}
                className="lbx-btn lbx-btn--primary"
              >
                Sign in to Workspace <ArrowRight aria-hidden="true" className="rtl:-scale-x-100" />
              </button>
            )}
            {action && (
              <Link to={action.to} className="lbx-btn lbx-btn--ghost">
                {action.label}
              </Link>
            )}
          </>
        }
        layers={
          <ProductLayers focus="erp" soon={canOpenJobs ? [] : ['jobs']} onNavigate={onLayerLink} />
        }
      />

      <section className="mx-auto max-w-7xl px-4 py-12 sm:px-6">
        <header className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h2 className="text-2xl font-bold text-ink">Core operational pillars</h2>
            <p className={cn(chromeText.sm, 'mt-1 text-ink2')}>
              Every app shares one ledger, one product catalog, and one permissions model.
            </p>
          </div>
          <Link
            to={ERP_PATHS.publicProduct}
            className={cn(
              chromeText.sm,
              focusRing,
              'inline-flex items-center gap-1.5 rounded-sm font-medium text-accent hover:underline',
            )}
          >
            View all modules{' '}
            <ArrowRight aria-hidden="true" className="size-3.5 shrink-0 rtl:-scale-x-100" />
          </Link>
        </header>
        <div className="mt-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {featured.map((mod) => {
            const Icon = mod.icon;
            return (
              <Link
                key={mod.id}
                to={`/erp/product/${mod.slug}`}
                className="erp-card group flex flex-col gap-2 border p-5"
              >
                <div className="flex items-center justify-between">
                  <span className="grid size-9 place-items-center rounded-[var(--erp-tile-radius)] bg-panel2 text-accent">
                    <Icon className="size-4" aria-hidden="true" />
                  </span>
                  <Chip>{getCategoryLabel(mod.category)}</Chip>
                </div>
                <h3 className="mt-1 text-base font-semibold text-ink group-hover:text-accent">
                  {mod.label}
                </h3>
                <p className={cn(chromeText.sm, 'text-ink2')}>{mod.tagline}</p>
                <ul className="mt-auto space-y-1 pt-2 text-xs text-ink3">
                  {mod.highlights.slice(0, 3).map((h) => (
                    <li key={h} className="flex items-center gap-1.5">
                      <Check className="size-3 text-good" aria-hidden="true" /> {h}
                    </li>
                  ))}
                </ul>
              </Link>
            );
          })}
        </div>
      </section>

      <section className="border-y border-edge bg-panel/60 py-12">
        <div className="mx-auto max-w-7xl px-4 sm:px-6">
          <h2 className="text-2xl font-bold text-ink">Built for every operating model</h2>
          <div className="mt-6 grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            {PUBLIC_SOLUTIONS.map((sol) => (
              <Link
                key={sol.slug}
                to={`/erp/solutions/${sol.slug}`}
                className="erp-card flex flex-col gap-2 border p-5"
              >
                <h3 className="text-base font-semibold text-ink">{sol.title}</h3>
                <p className={cn(chromeText.xs, 'text-ink3')}>{sol.subtitle}</p>
                <p className={cn(chromeText.sm, 'mt-1 text-ink2')}>{sol.description}</p>
              </Link>
            ))}
          </div>
        </div>
      </section>

      <section className="mx-auto max-w-7xl px-4 py-12 sm:px-6">
        <h2 className="text-2xl font-bold text-ink">Full application directory</h2>
        <div className="mt-6 grid gap-6 md:grid-cols-2 lg:grid-cols-3">
          {groups.map((group) => (
            <div
              key={group.key}
              className="rounded-[var(--radius)] border border-edge bg-panel p-4"
            >
              <h3 className={cn(chromeText.xs, 'font-semibold text-ink3 uppercase')}>
                {group.label}
              </h3>
              <ul className="mt-3 space-y-2">
                {group.modules.map((mod) => {
                  const Icon = mod.icon;
                  return (
                    <li key={mod.id}>
                      <Link
                        to={`/erp/product/${mod.slug}`}
                        className="flex items-center gap-2 rounded px-2 py-1 text-sm text-ink hover:bg-panel2"
                      >
                        <Icon className="size-3.5 text-ink3" aria-hidden="true" />
                        <span className="font-medium">{mod.label}</span>
                      </Link>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </div>
      </section>

      <div className="mx-auto max-w-4xl px-4 pb-16 sm:px-6">
        <DemoRequestPanel heading="Book a guided ERP demo" />
      </div>
    </PublicSiteFrame>
  );
}

/* ── Product Overview (`/product`) ──────────────────────────────────────── */

export function PublicProductOverviewPage() {
  useDocumentTitle(pageTitle('Product modules · Linear ERP'));
  const groups = getModulesGroupedByCategory();

  return (
    <PublicSiteFrame>
      <div className="mx-auto max-w-7xl space-y-10 px-4 py-12 sm:px-6">
        <div>
          <h1 className="text-3xl font-bold text-ink">Product suite</h1>
          <p className="mt-2 max-w-2xl text-ink2">
            Every module in Linear ERP is native, permission-scoped, and ready to toggle per tenant.
          </p>
        </div>
        {groups.map((group) => (
          <section key={group.key} className="space-y-4">
            <h2 className="text-xl font-semibold text-ink">{group.label}</h2>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {group.modules.map((mod) => {
                const Icon = mod.icon;
                return (
                  <Link
                    key={mod.id}
                    to={`/erp/product/${mod.slug}`}
                    className="erp-card flex flex-col gap-2 border p-5"
                  >
                    <div className="flex items-center gap-2.5">
                      <Icon className="size-4 text-accent" aria-hidden="true" />
                      <h3 className="font-semibold text-ink">{mod.label}</h3>
                    </div>
                    <p className={cn(chromeText.sm, 'text-ink2')}>{mod.tagline}</p>
                    <p className={cn(chromeText.xs, 'text-ink3')}>{mod.description}</p>
                  </Link>
                );
              })}
            </div>
          </section>
        ))}
      </div>
    </PublicSiteFrame>
  );
}

/* ── Single Product Module (`/product/:slug`) ───────────────────────────── */

export function PublicModulePage() {
  const { slug = '' } = useParams();
  const mod = getModuleBySlug(slug);
  useDocumentTitle(pageTitle(mod ? `${mod.label} · Linear ERP` : 'Module not found · Linear ERP'));

  if (!mod) {
    return (
      <PublicSiteFrame>
        <div className="mx-auto max-w-3xl px-4 py-16">
          <EmptyState
            title="Module not found"
            hint={`No product module matches "${slug}".`}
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

  return (
    <PublicSiteFrame>
      <div className="mx-auto max-w-5xl space-y-10 px-4 py-12 sm:px-6">
        <div>
          <Link
            to={ERP_PATHS.publicProduct}
            className={cn(chromeText.xs, 'inline-flex items-center gap-1 text-ink3 hover:text-ink')}
          >
            <ArrowLeft className="size-3.5" /> All product modules
          </Link>
          <div className="mt-4 flex items-center gap-3">
            <span className="grid size-11 place-items-center rounded-[var(--radius)] bg-panel2 text-accent">
              <Icon className="size-5" aria-hidden="true" />
            </span>
            <div>
              <Chip>{getCategoryLabel(mod.category)}</Chip>
              <h1 className="mt-1 text-3xl font-bold text-ink">{mod.label}</h1>
            </div>
          </div>
          <p className="mt-3 text-lg font-medium text-ink2">{mod.tagline}</p>
          <p className="mt-2 max-w-3xl text-sm text-ink2">{mod.description}</p>
          <div className="mt-5 flex flex-wrap gap-2">
            {mod.highlights.map((h) => (
              <Chip key={h} tone="good" icon={<Check className="size-3" />}>
                {h}
              </Chip>
            ))}
          </div>
        </div>

        <div className="grid gap-5 md:grid-cols-2">
          {mod.sections.map((sec) => (
            <section
              key={sec.title}
              className="rounded-[var(--radius)] border border-edge bg-panel p-5"
            >
              <h2 className="text-base font-semibold text-ink">{sec.title}</h2>
              <p className={cn(chromeText.sm, 'mt-1 text-ink2')}>{sec.description}</p>
              <ul className="mt-3 space-y-1.5 text-sm text-ink2">
                {sec.bullets.map((b) => (
                  <li key={b} className="flex items-start gap-2">
                    <Check className="mt-1 size-3.5 shrink-0 text-good" aria-hidden="true" />
                    <span>{b}</span>
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>

        {related.length > 0 && (
          <section className="space-y-3 border-t border-edge pt-8">
            <h2 className="text-lg font-semibold text-ink">Works seamlessly with</h2>
            <div className="grid gap-3 sm:grid-cols-3">
              {related.map((rel) => {
                const RelIcon = rel.icon;
                return (
                  <Link
                    key={rel.id}
                    to={`/erp/product/${rel.slug}`}
                    className="flex items-center gap-2.5 rounded-[var(--radius)] border border-edge bg-panel p-3.5 hover:border-accent/60"
                  >
                    <RelIcon className="size-4 text-accent" aria-hidden="true" />
                    <div className="min-w-0">
                      <div className="truncate text-sm font-medium text-ink">{rel.label}</div>
                      <div className="truncate text-xs text-ink3">{rel.tagline}</div>
                    </div>
                  </Link>
                );
              })}
            </div>
          </section>
        )}

        <DemoRequestPanel heading={`See ${mod.label} in action`} />
      </div>
    </PublicSiteFrame>
  );
}

/* ── Features Index (`/features`) ───────────────────────────────────────── */

export function PublicFeaturesIndexPage() {
  useDocumentTitle(pageTitle('Feature catalog · Linear ERP'));
  const searchRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState<PublicCategoryKey | 'all'>('all');

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return PUBLIC_FEATURES.filter((f) => {
      if (category !== 'all' && f.category !== category) return false;
      if (!q) return true;
      return (
        f.title.toLowerCase().includes(q) ||
        f.summary.toLowerCase().includes(q) ||
        f.body.toLowerCase().includes(q)
      );
    });
  }, [query, category]);

  return (
    <PublicSiteFrame>
      <div className="mx-auto max-w-7xl space-y-6 px-4 py-12 sm:px-6">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h1 className="text-3xl font-bold text-ink">Feature catalog</h1>
            <p className="mt-1 text-ink2">
              {PUBLIC_FEATURES.length} documented platform capabilities across commerce, inventory,
              finance, HR, and automation.
            </p>
          </div>
          <label className="relative w-full sm:w-72">
            <span className="sr-only">Search features</span>
            <Search
              aria-hidden="true"
              className="pointer-events-none absolute start-2.5 top-1/2 size-4 -translate-y-1/2 text-ink3"
            />
            <TextInput
              ref={searchRef}
              id="erp-feature-search"
              name="feature-search"
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search capabilities…"
              className="ps-8"
            />
          </label>
        </div>

        <div className="flex flex-wrap gap-2" role="group" aria-label="Feature categories">
          <button
            type="button"
            aria-pressed={category === 'all'}
            onClick={() => setCategory('all')}
            className={cn(
              focusRing,
              'rounded-full border px-3 py-1 text-xs font-medium',
              category === 'all'
                ? 'border-accent bg-accent text-accent-ink'
                : 'border-edge bg-panel text-ink2 hover:text-ink',
            )}
          >
            All ({PUBLIC_FEATURES.length})
          </button>
          {PUBLIC_CATEGORIES.map((cat) => (
            <button
              key={cat.key}
              type="button"
              aria-pressed={category === cat.key}
              onClick={() => setCategory(cat.key)}
              className={cn(
                focusRing,
                'rounded-full border px-3 py-1 text-xs font-medium',
                category === cat.key
                  ? 'border-accent bg-accent text-accent-ink'
                  : 'border-edge bg-panel text-ink2 hover:text-ink',
              )}
            >
              {cat.label}
            </button>
          ))}
        </div>

        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {filtered.length === 0 && (
            <div className="erp-card col-span-full border p-5" role="status">
              <EmptyState
                title="No matching features"
                hint="Try another search or choose a different category."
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
          )}
          {filtered.map((feat) => {
            const Icon = feat.icon;
            return (
              <Link
                key={feat.slug}
                to={`/erp/features/${feat.slug}`}
                className="erp-card flex flex-col gap-2 border p-5"
              >
                <div className="flex items-center justify-between gap-2">
                  <Icon className="size-4 text-accent" aria-hidden="true" />
                  <Chip tone={feat.stage === 'ga' ? 'good' : 'warn'}>
                    {feat.stage.toUpperCase()}
                  </Chip>
                </div>
                <h2 className="text-base font-semibold text-ink">{feat.title}</h2>
                <p className={cn(chromeText.sm, 'text-ink2')}>{feat.summary}</p>
              </Link>
            );
          })}
        </div>
      </div>
    </PublicSiteFrame>
  );
}

/* ── Feature Detail (`/features/:slug`) ─────────────────────────────────── */

export function PublicFeatureDetailPage() {
  const { slug = '' } = useParams();
  const feat = getFeatureBySlug(slug);
  useDocumentTitle(pageTitle(feat ? `${feat.title} · Linear ERP` : 'Feature not found · Linear ERP'));

  if (!feat) {
    return (
      <PublicSiteFrame>
        <div className="mx-auto max-w-3xl px-4 py-16">
          <EmptyState
            title="Feature not found"
            action={
              <Link
                to={ERP_PATHS.publicFeatures}
                className="text-sm font-medium text-accent hover:underline"
              >
                Back to features
              </Link>
            }
          />
        </div>
      </PublicSiteFrame>
    );
  }

  const Icon = feat.icon;
  const related = getRelatedFeatures(feat.slug);
  const { prev, next } = getAdjacentFeatures(feat.slug);

  return (
    <PublicSiteFrame>
      <div className="mx-auto max-w-4xl space-y-8 px-4 py-12 sm:px-6">
        <div>
          <Link
            to={ERP_PATHS.publicFeatures}
            className={cn(chromeText.xs, 'inline-flex items-center gap-1 text-ink3 hover:text-ink')}
          >
            <ArrowLeft className="size-3.5" /> All features
          </Link>
          <div className="mt-4 flex items-center gap-3">
            <span className="grid size-10 place-items-center rounded-[var(--radius)] bg-panel2 text-accent">
              <Icon className="size-5" />
            </span>
            <Chip tone={feat.stage === 'ga' ? 'good' : 'warn'}>{feat.stage.toUpperCase()}</Chip>
            <Chip>{getCategoryLabel(feat.category)}</Chip>
          </div>
          <h1 className="mt-3 text-3xl font-bold text-ink">{feat.title}</h1>
          <p className="mt-2 text-lg text-ink2">{feat.summary}</p>
          <p className="mt-3 text-sm leading-relaxed text-ink2">{feat.body}</p>
        </div>

        {(feat.sections ?? []).length > 0 && (
          <div className="space-y-4">
            {(feat.sections ?? []).map((sec) => (
              <section
                key={sec.title}
                className="rounded-[var(--radius)] border border-edge bg-panel p-5"
              >
                <h2 className="text-base font-semibold text-ink">{sec.title}</h2>
                <p className={cn(chromeText.sm, 'mt-1 text-ink2')}>{sec.description}</p>
                {sec.bullets && (
                  <ul className="mt-3 space-y-1.5 text-sm text-ink2">
                    {sec.bullets.map((b) => (
                      <li key={b} className="flex items-start gap-2">
                        <Check className="mt-1 size-3.5 shrink-0 text-good" /> {b}
                      </li>
                    ))}
                  </ul>
                )}
              </section>
            ))}
          </div>
        )}

        {related.length > 0 && (
          <section className="space-y-3 border-t border-edge pt-6">
            <h2 className="text-lg font-semibold text-ink">Related features</h2>
            <div className="grid gap-3 sm:grid-cols-2">
              {related.map((r) => (
                <Link key={r.slug} to={`/erp/features/${r.slug}`} className="erp-card border p-4">
                  <div className="text-sm font-semibold text-ink">{r.title}</div>
                  <div className="mt-0.5 text-xs text-ink3">{r.summary}</div>
                </Link>
              ))}
            </div>
          </section>
        )}

        <nav
          aria-label="Adjacent features"
          className="flex flex-wrap items-center justify-between gap-3 border-t border-edge pt-6 text-sm"
        >
          {prev ? (
            <Link
              to={`/erp/features/${prev.slug}`}
              className={cn(
                focusRing,
                'inline-flex items-center gap-1.5 rounded-sm text-accent hover:underline',
              )}
            >
              <ArrowLeft aria-hidden="true" className="size-3.5 shrink-0 rtl:-scale-x-100" />{' '}
              {prev.title}
            </Link>
          ) : (
            <span />
          )}
          {next && (
            <Link
              to={`/erp/features/${next.slug}`}
              className={cn(
                focusRing,
                'inline-flex items-center gap-1.5 rounded-sm text-accent hover:underline',
              )}
            >
              {next.title}{' '}
              <ArrowRight aria-hidden="true" className="size-3.5 shrink-0 rtl:-scale-x-100" />
            </Link>
          )}
        </nav>
      </div>
    </PublicSiteFrame>
  );
}

/* ── Pricing (`/pricing`) ───────────────────────────────────────────────── */

export function PublicPricingPage() {
  useDocumentTitle(pageTitle('Pricing · Linear ERP'));
  const action = usePublicWorkspaceAction();
  return (
    <PublicSiteFrame>
      <div className="mx-auto max-w-6xl space-y-12 px-4 py-12 sm:px-6">
        <div className="text-center">
          <h1 className="text-3xl font-bold text-ink sm:text-4xl">
            Simple, transparent ERP pricing
          </h1>
          <p className="mx-auto mt-2 max-w-2xl text-ink2">
            Start with one company and expand across outlets, warehouses, and automated workflows at
            your own pace.
          </p>
        </div>

        <div className="grid gap-6 lg:grid-cols-3">
          {PRICING_TIERS.map((tier) => (
            <section
              key={tier.id}
              className={cn(
                'flex flex-col rounded-[var(--erp-section-radius)] border p-6',
                tier.highlighted ? 'border-accent bg-panel shadow-sm' : 'border-edge bg-panel',
              )}
            >
              <div className="flex items-center justify-between gap-2">
                <h2 className="text-lg font-bold text-ink">{tier.name}</h2>
                {tier.badge && <Chip tone="accent">{tier.badge}</Chip>}
              </div>
              <div className="mt-4 flex items-baseline gap-1.5">
                <span className="text-3xl font-bold text-ink tabular-nums">{tier.price}</span>
                <span className={cn(chromeText.xs, 'text-ink3')}>{tier.period}</span>
              </div>
              <p className={cn(chromeText.sm, 'mt-2 text-ink2')}>{tier.description}</p>
              <ul className="mt-5 flex-1 space-y-2 text-sm text-ink2">
                {tier.features.map((f) => (
                  <li key={f} className="flex items-center gap-2">
                    <Check className="size-4 shrink-0 text-good" aria-hidden="true" /> {f}
                  </li>
                ))}
              </ul>
              {action && (
                <Link
                  to={
                    tier.ctaAction === 'signup' && action.to === ERP_PATHS.onboarding
                      ? action.to
                      : '#demo'
                  }
                  className={cn(
                    focusRing,
                    'mt-6 block rounded-[var(--radius)] px-4 py-2 text-center text-sm font-semibold',
                    tier.highlighted
                      ? 'bg-accent text-accent-ink hover:opacity-95'
                      : 'border border-edge bg-bg text-ink hover:bg-panel2',
                  )}
                >
                  {tier.ctaAction === 'signup' ? action.label : tier.ctaLabel}
                </Link>
              )}
            </section>
          ))}
        </div>

        <section className="space-y-3">
          <h2 className="text-xl font-bold text-ink">Compare plans</h2>
          <div
            className="overflow-x-auto rounded-[var(--radius)] border border-edge bg-panel"
            tabIndex={0}
            role="region"
            aria-label="Pricing comparison"
          >
            <table className="w-full text-left text-sm">
              <thead className="border-b border-edge bg-panel2 text-xs text-ink3 uppercase">
                <tr>
                  <th scope="col" className="px-4 py-3">
                    Capability
                  </th>
                  <th scope="col" className="px-4 py-3">
                    Starter
                  </th>
                  <th scope="col" className="px-4 py-3">
                    Growth
                  </th>
                  <th scope="col" className="px-4 py-3">
                    Enterprise
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-edge">
                {PRICING_COMPARISON_ROWS.map((row) => (
                  <tr key={row.label}>
                    <td className="px-4 py-2.5 font-medium text-ink">{row.label}</td>
                    {([row.starter, row.growth, row.enterprise] as const).map((cell, i) => (
                      <td key={i} className="px-4 py-2.5 text-ink2">
                        {typeof cell === 'boolean' ? (cell ? 'Included' : '—') : cell}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>

        <section className="space-y-4">
          <h2 className="text-xl font-bold text-ink">Frequently asked questions</h2>
          <dl className="grid gap-4 md:grid-cols-2">
            {PRICING_FAQ.map((item) => (
              <div key={item.q} className="rounded-[var(--radius)] border border-edge bg-panel p-4">
                <dt className="font-semibold text-ink">{item.q}</dt>
                <dd className={cn(chromeText.sm, 'm-0 mt-1.5 text-ink2')}>{item.a}</dd>
              </div>
            ))}
          </dl>
        </section>

        <DemoRequestPanel heading="Need a custom enterprise quote?" />
      </div>
    </PublicSiteFrame>
  );
}

/* ── Industry Solutions (`/solutions/:slug`) ────────────────────────────── */

export function PublicSolutionPage() {
  const { slug = 'retail' } = useParams();
  const sol = getSolutionBySlug(slug);
  useDocumentTitle(pageTitle(sol ? `${sol.title} · Linear ERP` : 'Solution not found · Linear ERP'));

  if (!sol) {
    return (
      <PublicSiteFrame>
        <div className="mx-auto max-w-3xl px-4 py-16">
          <EmptyState title="Solution not found" />
        </div>
      </PublicSiteFrame>
    );
  }

  const modules = sol.moduleIds
    .map((id) => getModuleById(id))
    .filter((m): m is NonNullable<typeof m> => Boolean(m));

  return (
    <PublicSiteFrame>
      <div className="mx-auto max-w-5xl space-y-10 px-4 py-12 sm:px-6">
        <div className="flex flex-wrap gap-2">
          {PUBLIC_SOLUTIONS.map((s) => (
            <Link
              key={s.slug}
              to={`/erp/solutions/${s.slug}`}
              className={cn(
                focusRing,
                'rounded-full border px-3 py-1 text-xs font-medium',
                s.slug === sol.slug
                  ? 'border-accent bg-accent text-accent-ink'
                  : 'border-edge bg-panel text-ink2 hover:text-ink',
              )}
            >
              {s.title}
            </Link>
          ))}
        </div>

        <div>
          <h1 className="text-3xl font-bold text-ink">{sol.title}</h1>
          <p className="mt-1 text-lg text-ink2">{sol.subtitle}</p>
          <p className="mt-3 max-w-3xl text-sm text-ink2">{sol.description}</p>
          <div className="mt-4 flex flex-wrap gap-2">
            {sol.highlights.map((h) => (
              <Chip key={h} tone="good" icon={<Check className="size-3" />}>
                {h}
              </Chip>
            ))}
          </div>
        </div>

        <div className="grid gap-4 md:grid-cols-2">
          {sol.sections.map((sec) => (
            <section
              key={sec.title}
              className="rounded-[var(--radius)] border border-edge bg-panel p-5"
            >
              <h2 className="text-base font-semibold text-ink">{sec.title}</h2>
              <p className={cn(chromeText.sm, 'mt-2 text-ink2')}>{sec.body}</p>
            </section>
          ))}
        </div>

        {modules.length > 0 && (
          <section className="space-y-3">
            <h2 className="text-lg font-semibold text-ink">Recommended modules</h2>
            <div className="grid gap-3 sm:grid-cols-3">
              {modules.map((mod) => {
                const Icon = mod.icon;
                return (
                  <Link
                    key={mod.id}
                    to={`/erp/product/${mod.slug}`}
                    className="flex items-center gap-2.5 rounded-[var(--radius)] border border-edge bg-panel p-4 hover:border-accent/60"
                  >
                    <Icon className="size-4 text-accent" />
                    <div>
                      <div className="text-sm font-semibold text-ink">{mod.label}</div>
                      <div className="text-xs text-ink3">{mod.tagline}</div>
                    </div>
                  </Link>
                );
              })}
            </div>
          </section>
        )}

        <DemoRequestPanel heading={`Plan your ${sol.title.toLowerCase()} rollout`} />
      </div>
    </PublicSiteFrame>
  );
}

export { PublicLegalPage } from './PublicLegalPage';
