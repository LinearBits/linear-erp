import { useId, useState, type FormEvent } from 'react';
import { Btn, chromeText, cn, Field, TextInput, useToast } from '@linearbits/sdk/ui';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { stepSummary } from '../lib/stepWords';
import type { ListedTemplate } from '../lib/templateNeeds';
import { exitWords, instantiateTemplate } from '../lib/templates';
import { errorMessage, WORKFLOWS_KEY } from '../lib/workflowApi';
import { actionSteps, NeedsLines, startsWith } from '../components/TemplateItems';

/** What a template does, step by step, and what its workflow is called, before one is made. */
export function UseTemplateSheet({
  listed: { template, needs },
  appTitle,
  onCreated,
  onClose,
}: {
  readonly listed: ListedTemplate;
  readonly appTitle: (app: string) => string;
  readonly onCreated: (workflowId: string) => void;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const formId = useId();
  const [name, setName] = useState(template.name);
  const [busy, setBusy] = useState(false);

  const create = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || !name.trim()) return;
    setBusy(true);
    try {
      const doc = await instantiateTemplate(template.id, name);
      invalidateErpResources(WORKFLOWS_KEY);
      toast.push(`“${name.trim()}” is created. It stays off until you turn it on.`, 'success');
      onCreated(doc.id);
    } catch (err) {
      toast.push(errorMessage(err, 'Could not create a workflow from this template.'), 'error');
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      size="lg"
      onClose={onClose}
      title={`Use “${template.name}”`}
      subtitle="It makes a workflow of your own that you can change. It starts turned off."
      busy={busy}
      dirty={name !== template.name}
      footer={
        <>
          <SheetCancel />
          <Btn variant="primary" type="submit" form={formId} loading={busy} disabled={!name.trim()}>
            Create workflow
          </Btn>
        </>
      }
    >
      <form
        id={formId}
        noValidate
        className="flex flex-col gap-3"
        onSubmit={(event) => void create(event)}
      >
        <Field
          label="Name"
          required
          error={name.trim() ? undefined : 'Enter a name for the workflow'}
        >
          <TextInput
            autoFocus
            required
            value={name}
            onChange={(event) => setName(event.target.value)}
          />
        </Field>
        {template.description && (
          <p className={cn(chromeText.sm, 'm-0 text-ink2')}>{template.description}</p>
        )}
        <section className="flex flex-col gap-2">
          <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>What it does</h3>
          <ol
            className={cn(chromeText.sm, 'm-0 flex list-decimal flex-col gap-1.5 ps-5 text-ink2')}
          >
            <li>{startsWith(template)}</li>
            {actionSteps(template).map((step, index, steps) => (
              <li key={step.id}>
                {exitWords(step, steps[index - 1])}
                <span className="font-medium text-ink">{step.title}</span>
                <span className={cn(chromeText.xs, 'block text-ink3')}>
                  {stepSummary(step.kind, step.data)}
                </span>
              </li>
            ))}
          </ol>
        </section>
        <NeedsLines needs={needs} appTitle={appTitle} />
      </form>
    </Sheet>
  );
}
