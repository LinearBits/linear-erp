import { useState } from 'react';
import { TemplateGallery } from '@linearbits/shared/templates/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { Sheet } from '@erp/components/Sheet';
import { TASK_CODEC } from '../../lib/templateText';
import type { TaskTemplate } from '../../lib/templatePayloads';
import { TaskTemplateForm } from './TaskTemplateForm';
import { TaskTemplatePreview, taskTemplateMeta } from './TemplateCards';
import { SharedTemplatesNotice } from './SharedTemplatesNotice';
import { useTaskTemplates } from './useWorkTemplates';

/** Pick a task template and fill it in, over the board or a project. */
export function TaskTemplateSheet({
  project,
  onClose,
}: {
  readonly project?: ErpRecord | undefined;
  readonly onClose: () => void;
}) {
  const templates = useTaskTemplates();
  const [picked, setPicked] = useState<TaskTemplate | null>(null);
  if (picked) {
    return (
      <TaskTemplateForm
        key={picked.id}
        template={picked}
        templates={templates}
        project={project}
        onBack={() => setPicked(null)}
        onClose={onClose}
      />
    );
  }
  return (
    <Sheet
      open
      onClose={onClose}
      title="Task from a template"
      subtitle="Pick one, fill in the blanks, and check the steps before it is created."
    >
      <div className="flex flex-col gap-3">
        <SharedTemplatesNotice templates={templates} />
        <TemplateGallery
          {...templates.gallery}
          categories={TASK_CODEC.categories}
          onPick={setPicked}
          renderPreview={(template) => <TaskTemplatePreview template={template} />}
          renderMeta={(template) =>
            taskTemplateMeta(template, templates.companyIds.has(template.id))
          }
        />
      </div>
    </Sheet>
  );
}
