import { Link, useParams } from 'react-router-dom';
import { ArrowRightIcon, CheckIcon, LayersIcon } from 'lucide-react';
import { Chip, chromeText, cn, EmptyState } from '@linearbits/sdk/ui';
import { openAuthDialog } from '@/platform/session/authDialogStore';
import { useSiteContactEmail } from '@/platform/config/useSiteConfigFeatures';
import { ERP_PATHS } from '@erp/erpPaths';
import { useWorkspaceCreation } from '../erpRuntime';
import { getModuleById } from './data/modules';
import { PRICING_COMPARISON_ROWS, PRICING_FAQ, PRICING_TIERS } from './data/pricing';
import { PUBLIC_SOLUTIONS, getSolutionBySlug } from './data/solutions';
import {
  DemoRequestPanel,
  ErpSignedInActionBand,
  PublicSiteFrame,
  useErpPageTitle,
  useErpSignedIn,
  usePublicWorkspaceAction,
} from './PublicSiteFrame';

export function PublicPricingPage() {
  useErpPageTitle('Pricing · Linear ERP');
  const { signedIn, loading } = useErpSignedIn();
  const { selfServe } = useWorkspaceCreation();
  const action = usePublicWorkspaceAction();
  const contactEmail = useSiteContactEmail();

  return (
    <PublicSiteFrame
      level={3}
      crumbs={[
        { label: 'LinearBits', href: '/company' },
        { label: 'Linear ERP', href: ERP_PATHS.publicSite },
        { label: 'Pricing' },
      ]}
    >
      <section className="lb-band lb-band--tight" aria-labelledby="erp-pricing-title">
        <div className="lb-landing__container space-y-10">
          <div className="max-w-2xl">
            <p className="lb-eyebrow">
              <LayersIcon className="size-3.5" aria-hidden="true" />
              <span>Linear ERP plans</span>
            </p>
            <h1 id="erp-pricing-title" className="lb-section-title mt-2">
              Plans that grow from one store to multi-company operations
            </h1>
            <p className="lb-section-sub">
              Compare plans by users, companies, POS terminals, and support SLAs.
            </p>
          </div>

          <div className="grid gap-4 lg:grid-cols-3">
            {PRICING_TIERS.map((tier) => {
              const isCustomTier = tier.ctaAction !== 'signup';
              const signedInHref =
                tier.ctaAction === 'signup' && selfServe
                  ? ERP_PATHS.onboarding
                  : ERP_PATHS.workspace;
              const signedInLabel =
                tier.ctaAction === 'signup' && selfServe
                  ? 'Create company workspace'
                  : 'Open ERP Workspace';

              return (
                <section
                  key={tier.id}
                  className={cn(
                    'lb-card flex flex-col p-5',
                    tier.highlighted && 'border-border-brand ring-1 ring-border-brand/50 bg-surface-100',
                  )}
                >
                  <div className="flex items-center justify-between gap-2">
                    <h2 className="text-base font-bold text-foreground">{tier.name}</h2>
                    {tier.badge && <Chip tone="accent">{tier.badge}</Chip>}
                  </div>
                  <div className="mt-3 flex items-baseline gap-1.5">
                    <span className="text-3xl font-bold tabular-nums text-foreground">
                      {tier.price}
                    </span>
                    <span className={cn(chromeText.xs, 'text-foreground-lighter')}>
                      {tier.period}
                    </span>
                  </div>
                  <p className={cn(chromeText.sm, 'mt-2 text-foreground-light')}>
                    {tier.description}
                  </p>
                  <ul className="mt-4 flex-1 space-y-2 text-sm text-foreground-light">
                    {tier.features.map((f) => (
                      <li key={f} className="flex items-center gap-2">
                        <CheckIcon className="size-4 shrink-0 text-accent" aria-hidden="true" />
                        <span>{f}</span>
                      </li>
                    ))}
                  </ul>
                  {!loading &&
                    (signedIn ? (
                      isCustomTier ? (
                        <a
                          href={`mailto:${contactEmail}?subject=${encodeURIComponent(`Linear ERP ${tier.name} plan`)}`}
                          className={cn(
                            'lb-btn lb-btn--sm mt-5 w-full',
                            tier.highlighted ? 'lb-btn--primary' : 'lb-btn--ghost',
                          )}
                        >
                          <span>Contact sales</span>
                          <ArrowRightIcon className="size-3.5" aria-hidden="true" />
                        </a>
                      ) : (
                        <Link
                          to={signedInHref}
                          className={cn(
                            'lb-btn lb-btn--sm mt-5 w-full',
                            tier.highlighted ? 'lb-btn--primary' : 'lb-btn--ghost',
                          )}
                        >
                          <span>{signedInLabel}</span>
                          <ArrowRightIcon className="size-3.5" aria-hidden="true" />
                        </Link>
                      )
                    ) : action ? (
                      <Link
                        to={
                          tier.ctaAction === 'signup' && action.to === ERP_PATHS.onboarding
                            ? action.to
                            : '#demo'
                        }
                        className={cn(
                          'lb-btn lb-btn--sm mt-5 w-full',
                          tier.highlighted ? 'lb-btn--primary' : 'lb-btn--ghost',
                        )}
                      >
                        {tier.ctaAction === 'signup' ? action.label : tier.ctaLabel}
                      </Link>
                    ) : null)}
                </section>
              );
            })}
          </div>

          <section className="space-y-3">
            <div className="flex items-baseline justify-between gap-2">
              <h2 className="text-lg font-bold text-foreground">Compare plans</h2>
              <span className={cn(chromeText.xs, 'text-foreground-lighter sm:hidden')}>
                Swipe to compare →
              </span>
            </div>
            <div
              className="lb-card overflow-x-auto"
              tabIndex={0}
              role="region"
              aria-label="Pricing comparison"
            >
              <table className="w-full min-w-[32rem] text-left text-sm">
                <thead className="border-b border-border-default bg-surface-75 text-xs uppercase text-foreground-lighter">
                  <tr>
                    <th scope="col" className="min-w-[11rem] px-4 py-3">
                      Feature
                    </th>
                    <th scope="col" className="whitespace-nowrap px-4 py-3">
                      Starter
                    </th>
                    <th scope="col" className="whitespace-nowrap px-4 py-3">
                      Growth
                    </th>
                    <th scope="col" className="whitespace-nowrap px-4 py-3">
                      Enterprise
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-border-muted">
                  {PRICING_COMPARISON_ROWS.map((row) => (
                    <tr key={row.label}>
                      <td className="px-4 py-2.5 font-medium text-foreground">{row.label}</td>
                      {([row.starter, row.growth, row.enterprise] as const).map((cell, i) => (
                        <td key={i} className="whitespace-nowrap px-4 py-2.5 text-foreground-light">
                          {typeof cell === 'boolean' ? (cell ? 'Included' : '—') : cell}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </section>

          <section className="space-y-3">
            <h2 className="text-lg font-bold text-foreground">Frequently asked questions</h2>
            <dl className="grid gap-3 md:grid-cols-2">
              {PRICING_FAQ.map((item) => (
                <div key={item.q} className="lb-card p-4">
                  <dt className="text-sm font-semibold text-foreground">{item.q}</dt>
                  <dd className={cn(chromeText.sm, 'm-0 mt-1.5 text-foreground-light')}>
                    {item.a}
                  </dd>
                </div>
              ))}
            </dl>
          </section>
        </div>
      </section>

      {!loading && (
        <section className="lb-band lb-band--tight lb-band--surface">
          <div className="lb-landing__container">
            {signedIn ? (
              <ErpSignedInActionBand heading="Launch or manage your Linear ERP companies" />
            ) : (
              <DemoRequestPanel heading="Discuss pricing and request a demo" compact />
            )}
          </div>
        </section>
      )}
    </PublicSiteFrame>
  );
}

export function PublicSolutionPage() {
  const { slug = 'retail' } = useParams();
  const sol = getSolutionBySlug(slug);
  const { signedIn, loading } = useErpSignedIn();
  useErpPageTitle(sol ? `${sol.title} · Linear ERP` : 'Solution not found · Linear ERP');

  if (!sol) {
    return (
      <PublicSiteFrame
        level={3}
        crumbs={[
          { label: 'LinearBits', href: '/company' },
          { label: 'Linear ERP', href: ERP_PATHS.publicSite },
          { label: 'Solutions', href: '/erp/solutions/retail' },
          { label: 'Not found' },
        ]}
      >
        <div className="lb-landing__container py-16">
          <EmptyState title="Solution not found" />
        </div>
      </PublicSiteFrame>
    );
  }

  const modules = sol.moduleIds
    .map((id) => getModuleById(id))
    .filter((m): m is NonNullable<typeof m> => Boolean(m));

  return (
    <PublicSiteFrame
      level={3}
      crumbs={[
        { label: 'LinearBits', href: '/company' },
        { label: 'Linear ERP', href: ERP_PATHS.publicSite },
        { label: 'Solutions', href: '/erp/solutions/retail' },
        { label: sol.title },
      ]}
    >
      <section className="lb-band lb-band--tight" aria-labelledby="erp-solution-title">
        <div className="lb-landing__container space-y-8">
          <div className="flex flex-wrap gap-1.5" role="navigation" aria-label="Industry solutions">
            {PUBLIC_SOLUTIONS.map((s) => (
              <Link
                key={s.slug}
                to={`/erp/solutions/${s.slug}`}
                aria-current={s.slug === sol.slug ? 'page' : undefined}
                className={cn(
                  'rounded-full border px-3 py-1 text-xs font-medium transition-colors',
                  s.slug === sol.slug
                    ? 'border-border-brand bg-surface-100 font-semibold text-foreground'
                    : 'border-border-muted bg-studio text-foreground-light hover:text-foreground',
                )}
              >
                {s.title}
              </Link>
            ))}
          </div>

          <div className="flex flex-wrap items-start justify-between gap-4">
            <div className="max-w-3xl space-y-2">
              <h1 id="erp-solution-title" className="lb-section-title">
                {sol.title}
              </h1>
              <p className="text-base font-medium text-foreground">{sol.subtitle}</p>
              <p className="text-sm leading-relaxed text-foreground-light">{sol.description}</p>
              <div className="flex flex-wrap gap-2 pt-2">
                {sol.highlights.map((h) => (
                  <Chip key={h} tone="good" icon={<CheckIcon className="size-3" />}>
                    {h}
                  </Chip>
                ))}
              </div>
            </div>

            {!loading && (
              <div className="flex flex-wrap items-center gap-2">
                {signedIn ? (
                  <Link to={ERP_PATHS.workspace} className="lb-btn lb-btn--primary lb-btn--sm">
                    <span>Open ERP Workspace</span>
                    <ArrowRightIcon className="size-3.5" aria-hidden="true" />
                  </Link>
                ) : (
                  <button
                    tabIndex={0}
                    type="button"
                    onClick={() =>
                      openAuthDialog({ tab: 'login', source: `erp-solution-${sol.slug}` })
                    }
                    className="lb-btn lb-btn--primary lb-btn--sm"
                  >
                    <span>Sign in to Linear ERP</span>
                    <ArrowRightIcon className="size-3.5" aria-hidden="true" />
                  </button>
                )}
              </div>
            )}
          </div>

          <div className="grid gap-4 md:grid-cols-2">
            {sol.sections.map((sec) => (
              <section key={sec.title} className="lb-card p-5">
                <h2 className="text-base font-semibold text-foreground">{sec.title}</h2>
                <p className={cn(chromeText.sm, 'mt-2 text-foreground-light')}>{sec.body}</p>
              </section>
            ))}
          </div>

          {modules.length > 0 && (
            <section className="space-y-3">
              <h2 className="text-base font-bold text-foreground">Recommended modules</h2>
              <div className="grid gap-3 sm:grid-cols-3">
                {modules.map((mod) => {
                  const Icon = mod.icon;
                  return (
                    <Link
                      key={mod.id}
                      to={`/erp/product/${mod.slug}`}
                      className="lb-card lb-card--interactive flex items-center gap-2.5 p-4"
                    >
                      <Icon className="size-4 shrink-0 text-accent" aria-hidden="true" />
                      <div className="min-w-0">
                        <div className="truncate text-sm font-semibold text-foreground">
                          {mod.label}
                        </div>
                        <div className="truncate text-xs text-foreground-light">{mod.tagline}</div>
                      </div>
                    </Link>
                  );
                })}
              </div>
            </section>
          )}
        </div>
      </section>

      {!loading && (
        <section className="lb-band lb-band--tight lb-band--surface">
          <div className="lb-landing__container">
            {signedIn ? (
              <ErpSignedInActionBand heading={`Run ${sol.title.toLowerCase()} in Linear ERP`} />
            ) : (
              <DemoRequestPanel heading="Request a demo for your business" compact />
            )}
          </div>
        </section>
      )}
    </PublicSiteFrame>
  );
}
