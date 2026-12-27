import { useState } from 'react';
import { LayoutTemplateIcon } from 'lucide-react';
import { Btn, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { TemplateDetailsSheet } from '../components/TemplateDetailsSheet';
import { WorkflowGraphError } from '../lib/errors';
import { saveAsTemplate, TEMPLATES_KEY, type TemplateDetails } from '../lib/templates';
import type { BackendGraph } from '../lib/types';
import { errorMessage } from '../lib/workflowApi';

/** Keeps the steps on the canvas, saved or not, as a template for the company. */
export function SaveTemplateButton({
  name,
  readGraph,
}: {
  readonly name: string;
  /** The canvas as the API stores it; throws when a step cannot be saved. */
  readonly readGraph: () => BackendGraph;
}) {
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [saving, setSaving] = useState(false);

  const save = async (details: TemplateDetails) => {
    setSaving(true);
    try {
      await saveAsTemplate(details, readGraph());
      invalidateErpResources(TEMPLATES_KEY);
      toast.push(`${details.name.trim()} is now in Workflow templates.`, 'success');
      setOpen(false);
    } catch (err) {
      toast.push(
        err instanceof WorkflowGraphError
          ? err.message
          : errorMessage(err, 'Could not save the template.'),
        'error',
      );
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <Btn
        variant="quiet"
        icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
        title="Keep these steps as a template for new workflows"
        onClick={() => setOpen(true)}
      >
        Save as template
      </Btn>
      {open && (
        <TemplateDetailsSheet
          title="Save as template"
          initial={{ name: name.trim(), description: '', area: '' }}
          busy={saving}
          onClose={() => setOpen(false)}
          onSave={(details) => void save(details)}
        />
      )}
    </>
  );
}
