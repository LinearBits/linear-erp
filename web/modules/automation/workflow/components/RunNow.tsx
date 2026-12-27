import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { useToast } from '@linearbits/sdk/ui';
import { ConfirmDialog } from '@erp/components/Sheet';
import { workflowRunPath } from '@erp/components/automationPaths';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { entityNoun } from '@erp/kit/entity';
import type { RunStart } from '../lib/runSubject';
import { RUNS_KEY, startRun } from '../lib/runs';
import { errorMessage, WORKFLOWS_KEY } from '../lib/workflowApi';
import { ForRecordSheet } from './ForRecordSheet';

export interface StartableWorkflow {
  readonly id: string;
  readonly name: string;
  readonly recordType: string;
}

/** Starts a workflow that people start by hand: for a record when it is about one, after a last question otherwise. */
export function RunNow({
  workflow,
  onClose,
}: {
  readonly workflow: StartableWorkflow | null;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const navigate = useNavigate();
  const [busy, setBusy] = useState(false);
  if (!workflow) return null;
  const { id, name, recordType } = workflow;

  const run = async (start: RunStart) => {
    setBusy(true);
    try {
      const started = await startRun(id, start);
      invalidateErpResources(RUNS_KEY);
      invalidateErpResources(WORKFLOWS_KEY);
      toast.push(`“${name}” has started.`, 'success', {
        label: 'See the run',
        onClick: () => void navigate(workflowRunPath(started.id)),
      });
      onClose();
    } catch (err) {
      toast.push(errorMessage(err, 'Could not start the workflow.'), 'error');
    } finally {
      setBusy(false);
    }
  };

  return recordType ? (
    <ForRecordSheet
      open
      title={`Run “${name}”`}
      explains={`Its steps run at once for the ${entityNoun(recordType)} you choose: messages are sent and records change.`}
      entity={recordType}
      startLabel="Run now"
      busy={busy}
      onStart={(entityId) => void run({ entityType: recordType, entityId })}
      onClose={onClose}
    />
  ) : (
    <ConfirmDialog
      open
      title={`Run “${name}” now?`}
      body="Its steps run at once: messages are sent and records change."
      confirmLabel="Run now"
      busyLabel="Starting…"
      tone="primary"
      busy={busy}
      onConfirm={() => void run({})}
      onClose={onClose}
    />
  );
}
