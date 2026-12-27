import { useState } from 'react';
import { LayoutTemplateIcon, UsersIcon } from 'lucide-react';
import { TemplateGallery } from '@linearbits/shared/templates/ui';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { useErpBootstrap, useErpCan } from '@erp/hooks/useErpSession';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpStack, ErpToolbar } from '@erp/components/PageKit';
import { Segments } from '@erp/components/Segments';
import { PROJECT_CODEC, TASK_CODEC } from '../lib/templateText';
import type { ProjectTemplatePayload, TaskTemplatePayload } from '../lib/templatePayloads';
import { ProjectTemplateForm } from '../components/templates/ProjectTemplateForm';
import { SharedTemplatesNotice } from '../components/templates/SharedTemplatesNotice';
import { TaskTemplateForm } from '../components/templates/TaskTemplateForm';
import {
  ProjectTemplatePreview,
  projectTemplateMeta,
  TaskTemplatePreview,
  taskTemplateMeta,
} from '../components/templates/TemplateCards';
import { useProjectTemplates, useTaskTemplates } from '../components/templates/useWorkTemplates';
import { WorkTemplateEditor, type TemplateSeed } from '../components/templates/WorkTemplateEditor';

type Kind = 'tasks' | 'projects';

const KINDS: readonly Kind[] = ['tasks', 'projects'];
const KIND_OPTIONS = [
  { value: 'tasks', label: 'Tasks' },
  { value: 'projects', label: 'Projects' },
] as const;

interface GalleryProps {
  /** The template whose form is open, from the address. */
  readonly openId: string;
  readonly onOpen: (id: string | null) => void;
}

function TaskGallery({ openId, onOpen }: GalleryProps) {
  const templates = useTaskTemplates();
  const [seed, setSeed] = useState<TemplateSeed<TaskTemplatePayload> | null>(null);
  const open = templates.view.templates.find((template) => template.id === openId);
  return (
    <>
      <SharedTemplatesNotice templates={templates} />
      <TemplateGallery
        {...templates.gallery}
        categories={TASK_CODEC.categories}
        headingLevel={2}
        onPick={(template) => onOpen(template.id)}
        onCreate={() => setSeed({})}
        createLabel="New task template"
        onEdit={setSeed}
        renderPreview={(template) => <TaskTemplatePreview template={template} />}
        renderMeta={(template) => taskTemplateMeta(template, templates.companyIds.has(template.id))}
        searchPlaceholder="Search task templates"
      />
      {open && (
        <TaskTemplateForm
          key={open.id}
          template={open}
          templates={templates}
          onClose={() => onOpen(null)}
        />
      )}
      {seed && <WorkTemplateEditor codec={TASK_CODEC} seed={seed} onClose={() => setSeed(null)} />}
    </>
  );
}

function ProjectGallery({ openId, onOpen }: GalleryProps) {
  const templates = useProjectTemplates();
  const [seed, setSeed] = useState<TemplateSeed<ProjectTemplatePayload> | null>(null);
  const open = templates.view.templates.find((template) => template.id === openId);
  return (
    <>
      <TemplateGallery
        {...templates.gallery}
        categories={PROJECT_CODEC.categories}
        headingLevel={2}
        onPick={(template) => onOpen(template.id)}
        onCreate={() => setSeed({})}
        createLabel="New project template"
        onEdit={setSeed}
        renderPreview={(template) => <ProjectTemplatePreview template={template} />}
        renderMeta={projectTemplateMeta}
        searchPlaceholder="Search project templates"
      />
      {open && (
        <ProjectTemplateForm
          key={open.id}
          template={open}
          templates={templates}
          onClose={() => onOpen(null)}
        />
      )}
      {seed && (
        <WorkTemplateEditor codec={PROJECT_CODEC} seed={seed} onClose={() => setSeed(null)} />
      )}
    </>
  );
}

/**
 * `/erp/collaboration/templates`: start a task with its steps, or a project
 * with its dated tasks, from a template. `?kind=projects` shows the plans and
 * `?use=<id>` opens one.
 */
export default function WorkTemplatesPage() {
  const can = useErpCan();
  const modules = useErpBootstrap().data?.enabledModules;
  const projectsOn = can('projects:create') && areBackendCodesEnabled(['timesheets'], modules);
  const [kindParam, setKind] = useQueryParam<Kind>('kind', 'tasks', { allowed: KINDS });
  const [openId, setOpenId] = useQueryParam('use', '');
  const kind = projectsOn ? kindParam : 'tasks';
  return (
    <ErpPage
      size="default"
      icon={LayoutTemplateIcon}
      eyebrow="Collaboration"
      title="Templates"
      description="Start a task with its steps, or a whole project with its dates."
      actions={
        <ButtonLink
          to={erpModulePath('collaboration', 'task-templates')}
          variant="ghost"
          icon={<UsersIcon aria-hidden="true" className="size-3.5" />}
        >
          Shared by the company
        </ButtonLink>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Kind of template"
          start={
            projectsOn && (
              <Segments
                label="Show templates for"
                options={KIND_OPTIONS}
                value={kind}
                onChange={setKind}
              />
            )
          }
          end={
            <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
              Templates you save follow your account. Colleagues do not see them.
            </p>
          }
        />
        {kind === 'tasks' ? (
          <TaskGallery openId={openId} onOpen={setOpenId} />
        ) : (
          <ProjectGallery openId={openId} onOpen={setOpenId} />
        )}
      </ErpStack>
    </ErpPage>
  );
}
