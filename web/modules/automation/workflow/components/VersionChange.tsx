import { useState } from 'react';
import { ChevronRightIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { listWorkflowRevisions, revisionsKey } from '../lib/workflowApi';
import { ReadGate } from './ReadGate';
import { WorkflowChangeList } from './WorkflowChangeList';

/** What a version would change in what the workflow does now, folded away where several wait. */
export function VersionChange({
  workflowId,
  revisionId,
  name,
  startsOpen = true,
}: {
  readonly workflowId: string;
  readonly revisionId: string;
  /** The workflow, for the name of the button. */
  readonly name?: string | undefined;
  readonly startsOpen?: boolean | undefined;
}) {
  const [open, setOpen] = useState(startsOpen);
  const revisions = useErpResource(open ? revisionsKey(workflowId) : null, (signal) =>
    listWorkflowRevisions(workflowId, signal),
  );
  const version = revisions.data?.find((each) => each.id === revisionId);
  const running = revisions.data?.find((each) => each.status === 'published');
  return (
    <div className="space-y-2">
      <button
        type="button"
        tabIndex={0}
        aria-expanded={open}
        aria-label={name ? `What would change: ${name}` : undefined}
        onClick={() => setOpen(!open)}
        className={cn(
          chromeText.sm,
          focusRing,
          'inline-flex items-center gap-1.5 rounded-[var(--radius)] text-ink2 hover:text-ink pointer-coarse:min-h-11',
        )}
      >
        <ChevronRightIcon
          aria-hidden="true"
          className={cn('size-3.5 shrink-0', open ? 'rotate-90' : 'rtl:-scale-x-100')}
        />
        What would change
      </button>
      {open && (
        <div className="ps-5">
          <ReadGate read={revisions} ready={revisions.data !== undefined} what="what would change">
            {version ? (
              <WorkflowChangeList before={running?.content} after={version.content} />
            ) : (
              <p className={cn(chromeText.sm, 'm-0 text-ink3')}>This version is gone.</p>
            )}
          </ReadGate>
        </div>
      )}
    </div>
  );
}
