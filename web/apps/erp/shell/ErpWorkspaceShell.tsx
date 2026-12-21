import { lazy, type ReactNode } from 'react';
import { ErpRegistryProvider } from '@erp/components/ErpRegistry';
import { ErpLayout } from '@erp/shell/ErpLayout';
import {
  ERP_MODULES,
  loadPosTerminalPage,
  loadSharedWorkflowPage,
} from '@erp/shell/moduleRegistry';
import { ErpRoutes } from '@erp/shell/ErpRoutes';
import { WorkspaceGate } from '@erp/shell/WorkspaceGate';

const WorkflowSharePage = lazy(loadSharedWorkflowPage);
const PosTerminalPage = lazy(loadPosTerminalPage);

function WithRegistry({ children }: { readonly children: ReactNode }) {
  return <ErpRegistryProvider modules={ERP_MODULES}>{children}</ErpRegistryProvider>;
}

/**
 * Everything under `/erp` that needs the module registry. It is a chunk of its
 * own because the registry carries every suite's entity definitions, which the
 * public site and the guest flows in `ErpRouterShell` never read.
 */
export function ErpWorkspaceShell() {
  return (
    <WithRegistry>
      <WorkspaceGate>
        <ErpLayout>
          <ErpRoutes />
        </ErpLayout>
      </WorkspaceGate>
    </WithRegistry>
  );
}

export function SharedWorkflowRoute() {
  return (
    <WithRegistry>
      <WorkflowSharePage />
    </WithRegistry>
  );
}

export function PosTerminalRoute() {
  return (
    <WithRegistry>
      <PosTerminalPage />
    </WithRegistry>
  );
}
