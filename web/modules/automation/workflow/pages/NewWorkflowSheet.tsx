import { useId, useRef, useState, type FormEvent } from 'react';
import { WorkflowIcon } from 'lucide-react';
import {
  Btn,
  chromeText,
  cn,
  Field,
  LivePreviewBlock,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { WorkflowGraphError } from '../lib/errors';
import { newStart, newWorkflow, startProblem } from '../lib/newWorkflow';
import { startWords, type StartSettings } from '../lib/startEvents';
import { createWorkflow, errorMessage, WORKFLOWS_KEY } from '../lib/workflowApi';
import { Alert } from '../components/Alert';
import { StartFields } from '../designer/StartFields';

/** Asks what a new workflow is called and how it starts, before anything is stored. */
export function NewWorkflowSheet({
  entity,
  event,
  onCreated,
  onClose,
}: {
  /** The kind of record it is for; empty when nothing was chosen before. */
  readonly entity: string;
  /** What starts it; empty when nothing was chosen before. */
  readonly event: string;
  readonly onCreated: (id: string) => void;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const nameRef = useRef<HTMLInputElement>(null);
  const [name, setName] = useState('');
  const [start, setStart] = useState<StartSettings>(() => newStart(event, entity));
  const [manualRecordType, setManualRecordType] = useState('');
  const [tried, setTried] = useState(false);
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const missing = startProblem(start);

  const create = async (submitted: FormEvent) => {
    submitted.preventDefault();
    setTried(true);
    setProblem('');
    if (busy) return;
    if (!name.trim()) nameRef.current?.focus();
    if (!name.trim() || missing) return;
    setBusy(true);
    try {
      const { graph, tags } = newWorkflow(start, manualRecordType);
      const doc = await createWorkflow(name.trim(), graph, tags);
      invalidateErpResources(WORKFLOWS_KEY);
      onCreated(doc.id);
    } catch (err) {
      if (err instanceof WorkflowGraphError) setProblem(err.message);
      else toast.push(errorMessage(err, 'Could not create the workflow.'), 'error');
      setBusy(false);
    }
  };

  return (
    <ErpDialog
      open
      size="xlarge"
      padded={false}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-100 text-ink2">
          <WorkflowIcon className="size-4" aria-hidden="true" />
        </span>
      }
      onClose={onClose}
      title="New workflow"
      subtitle="It starts turned off: add its steps, then turn it on."
      className="md:max-w-[min(62rem,calc(100vw-2rem))]"
      busy={busy}
      dirty={name.trim() !== ''}
      onSubmitShortcut={() => {
        if (!busy) formRef.current?.requestSubmit();
      }}
      footer={
        <>
          <ErpDialogCancel />
          <Btn variant="primary" type="submit" form={formId} loading={busy}>
            Create workflow
          </Btn>
        </>
      }
    >
      <form
        ref={formRef}
        id={formId}
        noValidate
        className="grid min-h-0 flex-1 grid-cols-1 divide-y divide-border-default md:grid-cols-2 md:divide-x md:divide-y-0"
        onSubmit={(submitted) => void create(submitted)}
      >
        <div className="flex min-w-0 flex-col gap-4 p-4 sm:p-5">
          <Field
            label="Name"
            required
            hint="Use an action-oriented name teammates recognize in run logs."
            error={tried && !name.trim() ? 'Enter a name for the workflow' : undefined}
          >
            <TextInput
              ref={nameRef}
              autoFocus
              required
              value={name}
              placeholder="Tell the manager about large orders"
              onChange={({ target }) => setName(target.value)}
            />
          </Field>
          <LivePreviewBlock label="Rule summary">
            <p aria-live="polite" className={cn(chromeText.sm, 'm-0 text-ink2')}>
              {missing
                ? 'Complete the trigger options on the right to preview.'
                : `${startWords(start)}.`}
            </p>
          </LivePreviewBlock>
          {tried && missing && <Alert tone="bad">{missing}</Alert>}
          {problem && <Alert tone="bad">{problem}</Alert>}
        </div>
        <section className="flex min-w-0 flex-col gap-3 bg-surface-75/40 p-4 sm:p-5">
          <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>How it starts</h3>
          <StartFields
            start={start}
            onStart={(patch) => setStart((current) => ({ ...current, ...patch }))}
            manualRecordType={manualRecordType}
            onManualRecordType={setManualRecordType}
          />
        </section>
      </form>
    </ErpDialog>
  );
}
