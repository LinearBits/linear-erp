import { Link } from 'react-router-dom';
import { ArrowRightIcon, LayersIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import { openAuthDialog } from '@/platform/session/authDialogStore';
import { ERP_PATHS } from '@erp/erpPaths';
import { ErpLiveWorkflowDemo } from './ErpLiveWorkflowDemo';
import { ErpModuleExplorer } from './ErpModuleExplorer';
import {
  DemoRequestPanel,
  ErpSignedInActionBand,
  PublicSiteFrame,
  useErpPageTitle,
  useErpSignedIn,
  usePublicWorkspaceAction,
} from './PublicSiteFrame';

export function PublicHomePage({ embedded = false }: { readonly embedded?: boolean | undefined }) {
  useErpPageTitle('Linear ERP — Open, modular sales, inventory, and finance', !embedded);
  const { signedIn, loading } = useErpSignedIn();
  const action = usePublicWorkspaceAction();

  return (
    <PublicSiteFrame
      showHeader={!embedded}
      level={2}
      crumbs={[{ label: 'LinearBits', href: '/company' }, { label: 'Linear ERP' }]}
    >
      <section className="lb-band lb-band--hero" aria-labelledby="erp-hero-title">
        <div className="lb-landing__container lb-hero-grid">
          <div>
            <p className="lb-eyebrow">
              <LayersIcon className="size-3.5" aria-hidden="true" />
              <span>Linear ERP · Open ERP</span>
            </p>
            <h1 id="erp-hero-title" className="lb-hero-title">
              Keep orders, stock, and payments <span className="lb-hero-accent">in sync.</span>
            </h1>
            <p className="lb-hero-lede">
              An open, modular ERP for modern operations. Follow every order from quote to payment,
              sync stock across locations, and run purchasing, accounting, HR, and payroll in one
              workspace.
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
          </div>

          <ErpLiveWorkflowDemo signedIn={signedIn} />
        </div>
      </section>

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
    </PublicSiteFrame>
  );
}
