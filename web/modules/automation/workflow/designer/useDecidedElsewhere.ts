import { useCallback, useEffect, useEffectEvent, useState } from 'react';
import { useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useAutomationChangeSync, type AutomationChangeEvent } from '../lib/automationCatalog';
import { getWorkflow, type WorkflowDocument } from '../lib/workflowApi';

/** A decision made on this page is heard here too; by then the page has taken it over itself. */
const SETTLE_MS = 1500;

/** Tells an open workflow that somebody else approved the version that waited, or sent it back. */
export function useDecidedElsewhere({
  workflowId,
  waiting,
  onDecided,
  onSeeWhy,
}: {
  readonly workflowId: string;
  /** The id of the version that waits; empty when none does. */
  readonly waiting: string;
  readonly onDecided: (stored: WorkflowDocument, approved: boolean) => void;
  /** Shows the versions, with why one was sent back. */
  readonly onSeeWhy: () => void;
}): void {
  const toast = useToast();
  const [heard, setHeard] = useState(0);
  const [asked, setAsked] = useState(0);
  useAutomationChangeSync(
    useCallback(
      ({ kind, id }: AutomationChangeEvent) => {
        if (kind === 'module' || (kind === 'workflow' && (!id || id === workflowId)))
          setHeard((times) => times + 1);
      },
      [workflowId],
    ),
  );

  useEffect(() => {
    if (!heard) return undefined;
    const timer = window.setTimeout(() => setAsked(heard), SETTLE_MS);
    return () => window.clearTimeout(timer);
  }, [heard]);
  const { data: latest } = useErpResource(
    asked && waiting ? `workflow:waiting:${workflowId}:${waiting}:${asked}` : null,
    (signal) => getWorkflow(workflowId, signal),
  );

  const decided = useEffectEvent((stored: WorkflowDocument) => {
    const approved = stored.publishedRevisionId === waiting;
    invalidateErpResources(`workflow:revisions:${workflowId}`);
    if (!approved)
      toast.push('The version that waited for approval was sent back.', 'warn', {
        label: 'See why',
        onClick: onSeeWhy,
      });
    else if (stored.enabled)
      toast.push(
        `Version ${stored.publishedRevisionNumber} was approved. Runs use it from now on.`,
        'success',
      );
    else
      toast.push(
        `Version ${stored.publishedRevisionNumber} was approved. Nothing starts the workflow until you turn it on.`,
        'warn',
      );
    onDecided(stored, approved);
  });

  useEffect(() => {
    if (latest && latest.pendingRevisionId !== waiting) decided(latest);
  }, [latest, waiting]);
}
