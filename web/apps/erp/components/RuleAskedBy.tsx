import { Link } from 'react-router-dom';
import { cn, focusRing } from '@linearbits/sdk/ui';
import { workflowDesignerPath, workflowRunPath } from './automationPaths';
import type { RuleAsker } from './automationRecord';

/** Who had a rule asked: a workflow, with the way to that run of it, or a person. */
export function RuleAskedBy({ by }: { readonly by: RuleAsker }) {
  if (!by.workflowName) return `Asked by ${by.name}`;
  return (
    <>
      Asked by the workflow{' '}
      <Link
        to={by.runId ? workflowRunPath(by.runId) : workflowDesignerPath(by.workflowId)}
        className={cn(focusRing, 'rounded-sm text-accent underline-offset-2 hover:underline')}
      >
        {by.workflowName}
      </Link>
    </>
  );
}
