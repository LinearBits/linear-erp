import { Link } from 'react-router-dom';
import { ArrowRightIcon, ChevronRightIcon, LayersIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { cn } from '@/lib/utils/cn';
import { openAuthDialog } from '@/platform/session/authDialogStore';
import { ERP_PATHS } from '@erp/erpPaths';
import { PUBLIC_CATEGORIES, getCategoryIconTint } from './data/categories';
import { getModulesGroupedByCategory } from './data/modules';
import { PUBLIC_SOLUTIONS } from './data/solutions';
import { ErpOperationPreview } from './ErpOperationPreview';
import {
  DemoRequestPanel,
  PublicSiteFrame,
  solutionIcon,
  useErpPageTitle,
  useErpSignedIn,
  usePublicWorkspaceAction,
} from './PublicSiteFrame';
import './erp-public-site.css';

export function PublicHomePage({ embedded = false }: { readonly embedded?: boolean | undefined }) {
  useErpPageTitle(
    'Linear ERP — Stock, sales, and accounting on one ledger',
    !embedded,
    'Run point of sale, inventory, purchasing, double-entry finance, and payroll on one database with live approval rules.',
  );
  const { signedIn, loading } = useErpSignedIn();
  const action = usePublicWorkspaceAction();
  const domainGroups = getModulesGroupedByCategory();

  return (
    <PublicSiteFrame
      showHeader={!embedded}
      level={2}
      crumbs={[{ label: 'LinearBits', href: '/company' }, { label: 'Linear ERP' }]}
    >
      <div className="erp-site">
        <section className="erp-site-hero" aria-labelledby="erp-hero-title">
          <div className="lb-landing__container erp-site-hero__layout">
            <div>
              <p className="erp-site-hero__label">
                <LayersIcon className="size-3.5" aria-hidden="true" />
                <span>Linear ERP</span>
              </p>
              <h1 id="erp-hero-title" className="erp-site-hero__title">
                One system for stock, sales, and books.
              </h1>
              <p className="erp-site-hero__lede">
                Run point of sale, inventory, purchasing, double-entry finance, and payroll on one
                database—with live rules that check every order before it posts.
              </p>

              <div className="lb-hero-actions">
                {loading ? (
                  <span className="lb-header__skeleton h-10 w-40" aria-hidden="true" />
                ) : signedIn ? (
                  <>
                    <Link to={ERP_PATHS.workspace} className="lb-btn lb-btn--primary">
                      <span>Open ERP Workspace</span>
                      <ArrowRightIcon className="size-4" aria-hidden="true" />
                    </Link>
                    {action && (
                      <Link to={action.to} className="lb-btn lb-btn--ghost">
                        {action.label}
                      </Link>
                    )}
                  </>
                ) : (
                  <>
                    <Btn
                      type="button"
                      variant="primary"
                      onClick={() => openAuthDialog({ tab: 'login', source: 'erp-home-hero' })}
                      className="lb-btn lb-btn--primary focus-visible:outline-none"
                    >
                      <span>Sign in to Linear ERP</span>
                      <ArrowRightIcon className="size-4" aria-hidden="true" />
                    </Btn>
                    {action && (
                      <Link to={action.to} className="lb-btn lb-btn--ghost">
                        {action.label}
                      </Link>
                    )}
                  </>
                )}
              </div>

              <ul className="erp-site-hero__facts">
                <li>Double-entry ledger</li>
                <li>Live approval rules</li>
                <li>Per-tenant PostgreSQL isolation</li>
              </ul>
            </div>

            <ErpOperationPreview />
          </div>
        </section>

        <section className="erp-band erp-band--surface" aria-labelledby="erp-modules-heading">
          <div className="lb-landing__container space-y-6">
            <div className="erp-section-head">
              <div>
                <h2 id="erp-modules-heading" className="erp-section-title">
                  Six suites, one database
                </h2>
                <p className="erp-section-sub">
                  Enable only the domains you need across retail, operations, finance, people,
                  service, and automation.
                </p>
              </div>
              <Link to={ERP_PATHS.publicProduct} className="erp-inline-link">
                <span>Full module catalog</span>
                <ChevronRightIcon className="size-4" aria-hidden="true" />
              </Link>
            </div>

            <div className="erp-domain-grid">
              {domainGroups.map((group) => {
                const categoryMeta = PUBLIC_CATEGORIES.find((c) => c.key === group.key);
                const tintClass = getCategoryIconTint(group.key);
                const LeadIcon = group.modules[0]?.icon ?? LayersIcon;
                return (
                  <div key={group.key} className="erp-domain-cell">
                    <div className="flex items-start gap-3">
                      <span
                        className={cn(
                          'grid size-8 shrink-0 place-items-center rounded-lg border',
                          tintClass,
                        )}
                      >
                        <LeadIcon className="size-4" aria-hidden="true" />
                      </span>
                      <div className="min-w-0">
                        <h3 className="text-base font-semibold text-foreground">{group.label}</h3>
                        <p className="mt-1 text-xs leading-relaxed text-foreground-light">
                          {categoryMeta?.blurb ?? group.blurb}
                        </p>
                      </div>
                    </div>
                    <ul className="erp-domain-links">
                      {group.modules.map((mod) => (
                        <li key={mod.id}>
                          <Link to={`/erp/product/${mod.slug}`} className="erp-domain-link">
                            <span>{mod.label}</span>
                            <ChevronRightIcon
                              className="size-3.5 text-foreground-lighter"
                              aria-hidden="true"
                            />
                          </Link>
                        </li>
                      ))}
                    </ul>
                  </div>
                );
              })}
            </div>
          </div>
        </section>

        <section className="erp-band" aria-labelledby="erp-industries-heading">
          <div className="lb-landing__container space-y-6">
            <div className="erp-section-head">
              <div>
                <h2 id="erp-industries-heading" className="erp-section-title">
                  Built for how you operate
                </h2>
                <p className="erp-section-sub">
                  Pre-configured setups for stores, warehouses, multi-company groups, and service
                  teams.
                </p>
              </div>
            </div>

            <div className="erp-solutions-grid">
              {PUBLIC_SOLUTIONS.map((sol) => {
                const Icon = solutionIcon(sol.slug);
                return (
                  <Link
                    key={sol.slug}
                    to={`/erp/solutions/${sol.slug}`}
                    className="erp-solution-row group"
                  >
                    <span className="lb-tint-icon--amber grid size-9 shrink-0 place-items-center rounded-lg border">
                      <Icon className="size-4" aria-hidden="true" />
                    </span>
                    <div className="min-w-0 flex-1">
                      <h3 className="text-sm font-semibold text-foreground group-hover:text-accent">
                        {sol.title}
                      </h3>
                      <p className="mt-0.5 text-xs leading-relaxed text-foreground-light">
                        {sol.subtitle}
                      </p>
                    </div>
                    <ChevronRightIcon
                      className="size-4 shrink-0 text-foreground-lighter transition-transform group-hover:translate-x-0.5 group-hover:text-accent"
                      aria-hidden="true"
                    />
                  </Link>
                );
              })}
            </div>
          </div>
        </section>

        {!loading && !signedIn && (
          <section className="erp-band erp-band--tight erp-band--surface">
            <div className="lb-landing__container">
              <DemoRequestPanel heading="Request a Linear ERP demo" compact />
            </div>
          </section>
        )}
      </div>
    </PublicSiteFrame>
  );
}
