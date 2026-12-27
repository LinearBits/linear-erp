import { useState } from 'react';
import { BookmarkPlusIcon } from 'lucide-react';
import { Btn, useToast } from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { LOGIC_TEMPLATES_KEY, saveLogicTemplate } from '../lib/logicStudio';
import type { TemplateDetails } from '../lib/templates';
import { errorMessage } from '../lib/workflowApi';
import { TemplateDetailsSheet } from './TemplateDetailsSheet';

/** Keeps the rule's tables and definition as a template others can install. */
export function SaveRuleTemplateButton({
  ruleKey,
  disabled,
}: {
  readonly ruleKey: string;
  readonly disabled: boolean;
}) {
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [saving, setSaving] = useState(false);

  const save = async ({ name, description }: TemplateDetails) => {
    setSaving(true);
    try {
      await saveLogicTemplate(ruleKey, name, description);
      invalidateErpResources(LOGIC_TEMPLATES_KEY);
      toast.push(`${name.trim()} is now in this rule’s templates.`, 'success');
      setOpen(false);
    } catch (err) {
      toast.push(errorMessage(err, 'Could not save the template.'), 'error');
    } finally {
      setSaving(false);
    }
  };

  return (
    <>
      <Btn
        size="xs"
        variant="ghost"
        disabled={disabled}
        icon={<BookmarkPlusIcon aria-hidden="true" className="size-3" />}
        onClick={() => setOpen(true)}
      >
        Save as template
      </Btn>
      {open && (
        <TemplateDetailsSheet
          title="Save as template"
          subtitle="Saves the rule as it is now. People who open this rule can install it. It cannot be renamed or deleted here later."
          namePlaceholder="Strict discounts for the sale season"
          aboutPlaceholder="No discount over 10% without a manager."
          withArea={false}
          initial={{ name: '', description: '', area: '' }}
          busy={saving}
          onClose={() => setOpen(false)}
          onSave={(details) => void save(details)}
        />
      )}
    </>
  );
}
