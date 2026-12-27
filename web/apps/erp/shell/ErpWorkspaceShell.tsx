import { lazy, type ReactNode } from 'react';
import { ErpRegistryProvider } from '@erp/components/ErpRegistry';
import { RuleRefusals } from '@erp/components/RuleRefusals';
import { LeaveGuard } from '@erp/components/UnsavedChanges';
import { ErpLayout } from '@erp/shell/ErpLayout';
import {
  ERP_MODULES,
  loadPosCustomerScreenPage,
  loadPosTerminalPage,
  loadSharedWorkflowPage,
} from '@erp/shell/moduleRegistry';
import { ErpRoutes } from '@erp/shell/ErpRoutes';
import { WorkspaceGate } from '@erp/shell/WorkspaceGate';

const WorkflowSharePage = lazy(loadSharedWorkflowPage);
const PosTerminalPage = lazy(loadPosTerminalPage);
const PosCustomerScreenPage = lazy(loadPosCustomerScreenPage);

function WithRegistry({ children }: { readonly children: ReactNode }) {
  return (
    <ErpRegistryProvider modules={ERP_MODULES}>
      <RuleRefusals>{children}</RuleRefusals>
    </ErpRegistryProvider>
  );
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
        <LeaveGuard>
          <ErpLayout>
            <ErpRoutes />
          </ErpLayout>
        </LeaveGuard>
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

export function PosCustomerScreenRoute() {
  return (
    <WithRegistry>
      <PosCustomerScreenPage />
    </WithRegistry>
  );
}
