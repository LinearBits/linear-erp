import { useState } from 'react';
import { LayoutTemplateIcon, UsersIcon } from 'lucide-react';
import { TemplateGallery } from '@linearbits/shared/templates/ui';
import { areBackendCodesEnabled } from '@linearbits/sdk';
import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import type { TemplateDefinition } from '@linearbits/shared/templates';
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

function useGalleryOptions<T extends TemplateDefinition>({
  templates,
  savedIds,
  companyIds,
  sizeLabel,
  size,
}: {
  readonly templates: readonly T[];
  readonly savedIds: ReadonlySet<string>;
  readonly companyIds?: ReadonlySet<string>;
  readonly sizeLabel: string;
  readonly size: (template: T) => number;
}) {
  const [rawSource, setSource] = useQueryParam('source', '');
  const [rawSort, setSort] = useQueryParam('sort', '');
  const source =
    rawSource === 'personal' || rawSource === 'ready' || (rawSource === 'company' && companyIds)
      ? rawSource
      : '';
  const sort = rawSort === 'name' || rawSort === 'shortest' ? rawSort : '';
  const visible = templates.filter((item) => {
    if (!source) return true;
    const origin = savedIds.has(item.id)
      ? 'personal'
      : companyIds?.has(item.id)
        ? 'company'
        : 'ready';
    return origin === source;
  });
  if (sort)
    visible.sort(
      (a, b) => (sort === 'shortest' ? size(a) - size(b) : 0) || a.title.localeCompare(b.title),
    );
  return {
    visible,
    controls: (
      <ErpToolbar
        label="Template options"
        start={
          <>
            <select
              aria-label="Template source"
              className={cn(INPUT_CLS, 'w-auto')}
              value={source}
              onChange={(event) => setSource(event.target.value || null)}
            >
              <option value="">All sources</option>
              <option value="personal">My templates</option>
              {companyIds && <option value="company">Company templates</option>}
              <option value="ready">Ready-made templates</option>
            </select>
            <select
              aria-label="Template order"
              className={cn(INPUT_CLS, 'w-auto')}
              value={sort}
              onChange={(event) => setSort(event.target.value || null)}
            >
              <option value="">Default order</option>
              <option value="name">Name</option>
              <option value="shortest">{sizeLabel}</option>
            </select>
            {source && !visible.length && (
              <button
                tabIndex={0}
                type="button"
                className={cn(chromeText.sm, 'underline')}
                onClick={() => setSource(null)}
              >
                Show all sources
              </button>
            )}
          </>
        }
      />
    ),
  };
}

function MissingTemplate({ onOpen }: Pick<GalleryProps, 'onOpen'>) {
  return (
    <p className={cn(chromeText.sm, 'text-ink2')} role="status">
      This template is unavailable.{' '}
      <button type="button" tabIndex={0} className="underline" onClick={() => onOpen(null)}>
        Clear template link
      </button>
    </p>
  );
}

function TaskGallery({ openId, onOpen }: GalleryProps) {
  const templates = useTaskTemplates();
  const can = useErpCan();
  const { visible, controls } = useGalleryOptions({
    ...templates.gallery,
    ...(can('tasks:view') ? { companyIds: templates.companyIds } : {}),
    sizeLabel: 'Fewest steps first',
    size: (template) => template.payload.checklist.length,
  });
  const [seed, setSeed] = useState<TemplateSeed<TaskTemplatePayload> | null>(null);
  const open = templates.view.templates.find((template) => template.id === openId);
  return (
    <>
      <SharedTemplatesNotice templates={templates} />
      {templates.rows.data?.truncated && (
        <p role="status" className={cn(chromeText.sm, 'text-warn')}>
          Some company templates are missing. Open the company list to see all templates.
        </p>
      )}
      {openId && !open && !templates.rows.loading && <MissingTemplate onOpen={onOpen} />}
      {controls}
      <TemplateGallery
        {...templates.gallery}
        templates={visible}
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
  const { visible, controls } = useGalleryOptions({
    ...templates.gallery,
    sizeLabel: 'Fewest tasks first',
    size: (template) => template.payload.tasks.length,
  });
  const [seed, setSeed] = useState<TemplateSeed<ProjectTemplatePayload> | null>(null);
  const open = templates.view.templates.find((template) => template.id === openId);
  return (
    <>
      {openId && !open && <MissingTemplate onOpen={onOpen} />}
      {controls}
      <TemplateGallery
        {...templates.gallery}
        templates={visible}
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
  const [, setSource] = useQueryParam('source', '');
  if (!can('tasks:create'))
    return (
      <ErpPage title="Templates">
        <p>Task creation access is required.</p>
      </ErpPage>
    );
  return (
    <ErpPage
      size="default"
      icon={LayoutTemplateIcon}
      eyebrow="Collaboration"
      title="Templates"
      description="Start a task with its steps, or a whole project with its dates."
      actions={
        can('tasks:view') &&
        kind === 'tasks' && (
          <ButtonLink
            to={erpModulePath('collaboration', 'task-templates')}
            variant="ghost"
            icon={<UsersIcon aria-hidden="true" className="size-3.5" />}
          >
            Shared by the company
          </ButtonLink>
        )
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
                onChange={(next) => {
                  setKind(next);
                  setOpenId(null);
                  setSource(null);
                }}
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
