import { lazy, Suspense, useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowRightIcon, GitBranchIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { openAuthDialog } from '@/platform/session/authDialogStore';
import { ERP_PATHS } from '@erp/erpPaths';
import profQuestHeroArt from './art/hero-prof-quest.webp';
import type { ErpHeroTrackId } from './ErpDecisionFlowCanvas';
import { ErpDecisionWorkflowShowcase } from './ErpDecisionWorkflowShowcase';
import { ErpFeatureGallery } from './ErpFeatureGallery';
import { ErpModuleExplorer } from './ErpModuleExplorer';
import {
  DemoRequestPanel,
  ErpSignedInActionBand,
  PublicSiteFrame,
  useErpPageTitle,
  useErpSignedIn,
  usePublicWorkspaceAction,
} from './PublicSiteFrame';
import './erp-public-site.css';

const LazyErpDecisionFlowCanvas = lazy(() =>
  Promise.all([import('@xyflow/react/dist/style.css'), import('./ErpDecisionFlowCanvas')]).then(
    ([, m]) => ({ default: m.ErpDecisionFlowCanvas }),
  ),
);

const HERO_TRACKS: readonly {
  readonly id: ErpHeroTrackId;
  readonly label: string;
  readonly tone: 'emerald' | 'amber' | 'coral';
  readonly caption: string;
}[] = [
  {
    id: 'ledger',
    label: 'Auto-fill & post',
    tone: 'emerald',
    caption:
      'Passing transactions auto-fill terms and cost centers and post directly to the balanced general ledger.',
  },
  {
    id: 'approval',
    label: 'Approval gate',
    tone: 'amber',
    caption:
      'High-value orders or overrides pause cleanly at multi-stage approval chains with stand-in delegation.',
  },
  {
    id: 'block',
    label: 'Refuse & roll back',
    tone: 'coral',
    caption:
      'Policy violations stop inside the transaction with a named 422 rule message—zero partial writes.',
  },
];

export function PublicHomePage({ embedded = false }: { readonly embedded?: boolean | undefined }) {
  useErpPageTitle('Linear ERP — Decision-driven workflows, stock, and finance', !embedded);
  const { signedIn, loading } = useErpSignedIn();
  const action = usePublicWorkspaceAction();
  const [activeTrack, setActiveTrack] = useState<ErpHeroTrackId>('ledger');

  const track = HERO_TRACKS.find((item) => item.id === activeTrack) ?? HERO_TRACKS[0]!;

  return (
    <PublicSiteFrame
      showHeader={!embedded}
      level={2}
      crumbs={[{ label: 'LinearBits', href: '/company' }, { label: 'Linear ERP' }]}
    >
      <div className="erp-site">
        <section className="erp-site-hero" aria-labelledby="erp-hero-title">
          <div className="erp-site-hero__grid-bg" aria-hidden="true" />
          <div className="lb-landing__container erp-site-hero__layout">
            <div>
              <p className="erp-site-hero__kicker">
                <GitBranchIcon className="size-3.5" aria-hidden="true" />
                <span>Linear ERP · Decision-Driven Operations</span>
              </p>
              <h1 id="erp-hero-title" className="erp-site-hero__title">
                Decisions change dynamically. Operations stay in sync.
              </h1>
              <p className="lb-hero-lede">
                Put live decision tables, branching approval chains, and visual workflows in front
                of every order, till sale, stock move, and payroll run—backed by one double-entry
                ledger.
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

              <dl className="erp-site-hero__proof">
                <div className="erp-site-hero__proof-item">
                  <dt className="erp-site-hero__proof-dt">Decision hooks</dt>
                  <dd className="erp-site-hero__proof-dd">Every record &amp; action</dd>
                </div>
                <div className="erp-site-hero__proof-item">
                  <dt className="erp-site-hero__proof-dt">Change control</dt>
                  <dd className="erp-site-hero__proof-dd">2-person approval &amp; rollback</dd>
                </div>
                <div className="erp-site-hero__proof-item">
                  <dt className="erp-site-hero__proof-dt">Modular suites</dt>
                  <dd className="erp-site-hero__proof-dd">19 modules · 1 ledger</dd>
                </div>
                <div className="erp-site-hero__proof-item">
                  <dt className="erp-site-hero__proof-dt">Isolation</dt>
                  <dd className="erp-site-hero__proof-dd">PostgreSQL RLS per tenant</dd>
                </div>
              </dl>
            </div>

            <div className="erp-hero-stage">
              <div className="erp-hero-stage__frame">
                <span className="erp-hero-stage__cast-tag">
                  <span className="erp-hero-stage__cast-dot" aria-hidden="true" />
                  <span>Prof. Quest · Big O City</span>
                </span>
                <img
                  src={profQuestHeroArt}
                  alt="Prof. Quest, Big O City’s enthusiastic organizer, leaning over the interactive Linear ERP Decision Engine canvas"
                  width={370}
                  height={497}
                  fetchPriority="high"
                  decoding="async"
                  className="erp-hero-stage__character"
                />
                <figure className="erp-plate erp-plate--canvas m-0">
                  <div className="erp-plate__canvas">
                    <Suspense
                      fallback={
                        <div className="erp-flow-fallback" role="status">
                          Loading Decision Engine canvas…
                        </div>
                      }
                    >
                      <LazyErpDecisionFlowCanvas
                        activeTrack={activeTrack}
                        onSelectTrack={setActiveTrack}
                      />
                    </Suspense>
                  </div>
                  <figcaption className="erp-plate__bar">
                    <div
                      className="erp-track-pills"
                      role="group"
                      aria-label="Decision engine tracks"
                    >
                      {HERO_TRACKS.map((item) => (
                        <button
                          key={item.id}
                          tabIndex={0}
                          type="button"
                          aria-pressed={activeTrack === item.id}
                          data-tone={item.tone}
                          onClick={() => setActiveTrack(item.id)}
                          className="erp-track-pill"
                        >
                          <span
                            className={`erp-track-dot erp-track-dot--${item.tone}`}
                            aria-hidden="true"
                          />
                          <span>{item.label}</span>
                        </button>
                      ))}
                    </div>
                    <p className="m-0 w-full text-xs leading-relaxed text-foreground-light">
                      {track.caption}
                    </p>
                  </figcaption>
                </figure>
              </div>
            </div>
          </div>
        </section>

        <ErpDecisionWorkflowShowcase signedIn={signedIn} />

        <ErpFeatureGallery />

        <ErpModuleExplorer />

        {!loading && (
          <section className="lb-band lb-band--tight lb-band--surface">
            <div className="lb-landing__container">
              {signedIn ? (
                <ErpSignedInActionBand heading="Open your Linear ERP workspace" />
              ) : (
                <DemoRequestPanel heading="Request a Linear ERP demo" compact />
              )}
            </div>
          </section>
        )}
      </div>
    </PublicSiteFrame>
  );
}
