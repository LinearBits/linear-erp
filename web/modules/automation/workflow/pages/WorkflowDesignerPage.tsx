import { useParams } from 'react-router-dom';
import { ReactFlowProvider } from '@xyflow/react';
import { WorkflowIcon } from 'lucide-react';
import { EmptyState, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed } from '@erp/components/HubParts';
import { useErpSession } from '@erp/hooks/useErpSession';
import { WorkflowDesigner } from '../designer/WorkflowDesigner';
import { TextLink } from '../components/links';
import { useWorkflowDocument } from './useWorkflowDocument';

/**
 * `/erp/workflow/canvas/:workflowId`. Reads the workflow fresh on every open
 * (an editor must start from the server's current version) together with
 * React Flow's stylesheet, then hands both to the designer.
 */
export default function WorkflowDesignerPage() {
  const { workflowId = '' } = useParams();
  const session = useErpSession();
  const epoch = session.status === 'ready' ? session.epoch : 0;
  const { load, attempt, reload } = useWorkflowDocument(workflowId, epoch);

  if (load.status === 'ready') {
    return (
      <ReactFlowProvider>
        <WorkflowDesigner key={`${load.doc.id}:${attempt}`} doc={load.doc} onReload={reload} />
      </ReactFlowProvider>
    );
  }

  const back = <TextLink to={erpModulePath('workflow')}>Back to workflows</TextLink>;
  return (
    <ErpPage size="full" icon={WorkflowIcon} eyebrow="Workflows" title="Workflow designer" fill>
      <div className="flex flex-1 items-center justify-center p-8">
        {load.status === 'loading' ? (
          <div className="flex items-center gap-3" aria-busy="true">
            <Skeleton className="h-24 w-60" ariaLabel="Loading the workflow" />
            <Skeleton className="h-24 w-60 max-sm:hidden" />
          </div>
        ) : load.status === 'error' ? (
          <LoadFailed
            title="The workflow could not be opened"
            error={load.message}
            onRetry={reload}
            action={back}
            className="w-full max-w-lg"
          />
        ) : (
          <EmptyState icon={<WorkflowIcon />} title="This workflow does not exist" action={back} />
        )}
      </div>
    </ErpPage>
  );
}
