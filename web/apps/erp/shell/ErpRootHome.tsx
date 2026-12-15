import { Suspense } from 'react';
import { ErpRegistryProvider } from '@erp/components/ErpRegistry';
import { ErpLoading } from '@erp/components/ErpLoading';
import { ERP_MODULES } from './moduleRegistry';
import { WorkspaceGate } from './WorkspaceGate';
import { ErpLayout } from './ErpLayout';
import { ErpHome } from './ErpHome';

import '@erp/styles/erp.css';

/**
 * Signed-in `/` root entry: renders the unified platform Home directly inside
 * the app router — every module card links straight to its
 * canonical URL with zero intermediate routers or forwarding bridges.
 */
export default function ErpRootHome() {
  return (
    <ErpRegistryProvider modules={ERP_MODULES}>
      <Suspense fallback={<ErpLoading label="Loading Linear ERP…" />}>
        <WorkspaceGate backgroundDirectory>
          <ErpLayout>
            <ErpHome />
          </ErpLayout>
        </WorkspaceGate>
      </Suspense>
    </ErpRegistryProvider>
  );
}
