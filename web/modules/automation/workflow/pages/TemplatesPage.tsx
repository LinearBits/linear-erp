import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { LayoutGridIcon, LayoutTemplateIcon, ListIcon } from 'lucide-react';
import {
  cn,
  EmptyStatePresentational,
  RADIUS_SHELL,
  Select,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { useTemplateLibrary } from '@/lib/templates';
import { erpModulePath } from '@erp/erpPaths';
import { LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { ErpPage } from '@erp/components/ErpPage';
import { LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import {
  ErpGrid,
  ErpStack,
  ErpToolbar,
  ViewToggle,
  type ViewToggleOption,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { Segments } from '@erp/components/Segments';
import { ConfirmDialog } from '@erp/components/Sheet';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { useErpCan, useErpRole } from '@erp/hooks/useErpSession';
import {
  INSTALLED_KEY,
  installTemplate,
  isInstalled,
  listInstalled,
  mayInstallTemplates,
} from '../lib/marketplace';
import {
  deleteTemplate,
  filterTemplates,
  instantiateTemplate,
  listTemplates,
  TEMPLATE_AREAS,
  templateAreas,
  TEMPLATES_KEY,
  updateTemplate,
  type TemplateDetails,
  type TemplateFilter,
  type WorkflowTemplate,
} from '../lib/templates';
import { errorMessage, WORKFLOWS_KEY } from '../lib/workflowApi';
import { TextLink } from '../components/links';
import { TemplateDetailsSheet } from '../components/TemplateDetailsSheet';
import { TemplateCard, TemplateRow, type TemplateItemProps } from '../components/TemplateItems';
import { TemplateUseSheet, type TemplateAnswers } from '../components/TemplateUseSheet';

const FILTERS: readonly { readonly value: TemplateFilter; readonly label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'builtin', label: 'Built in' },
  { value: 'library', label: 'LinearBits library' },
  { value: 'own', label: 'Your organization' },
  { value: 'starred', label: 'Starred' },
];
const FILTER_VALUES: readonly TemplateFilter[] = FILTERS.map((f) => f.value);

const AREA_OPTIONS = [{ value: '', label: 'Every area' }, ...TEMPLATE_AREAS];
const AREA_VALUES: readonly string[] = AREA_OPTIONS.map((option) => option.value);

type TemplateView = 'cards' | 'list';
const VIEWS: readonly TemplateView[] = ['cards', 'list'];
const VIEW_OPTIONS: readonly ViewToggleOption<TemplateView>[] = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'list', label: 'List', icon: ListIcon },
];

/**
 * `/erp/workflow/templates`: starters to build a workflow from. Each opens with
 * its steps and its values to fill in, then the new workflow in the designer.
 */
export default function TemplatesPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const can = useErpCan();
  const resource = useErpResource(TEMPLATES_KEY, listTemplates);
  const [query, setQuery] = useQueryText('q');
  const [filter, setFilter] = useQueryParam<TemplateFilter>('source', 'all', {
    allowed: FILTER_VALUES,
  });
  const [view, setView] = useViewMode(VIEWS, 'cards');
  const [area, setArea] = useQueryParam('area', '', { allowed: AREA_VALUES });
  const [openId, setOpenId] = useQueryParam('use', '');
  const { stars, library } = useTemplateLibrary('erp', 'workflow-templates');
  const [creating, setCreating] = useState(false);
  const [editing, setEditing] = useState<WorkflowTemplate | null>(null);
  const [deleting, setDeleting] = useState<WorkflowTemplate | null>(null);
  const [saving, setSaving] = useState(false);
  const [installing, setInstalling] = useState<string | null>(null);
  const canUse = can('workflows:create');
  const canEdit = can('workflows:edit');
  const canDelete = can('workflows:delete');
  const canInstall = mayInstallTemplates(useErpRole());
  const installed = useErpResource(canInstall ? INSTALLED_KEY : null, listInstalled);

  const install = async (template: WorkflowTemplate) => {
    setInstalling(template.id);
    try {
      await installTemplate(template);
      invalidateErpResources(TEMPLATES_KEY);
      toast.push(`${template.name} installed for every company in the workspace`, 'success');
    } catch (err) {
      toast.push(errorMessage(err, 'Could not install this template.'), 'error');
    } finally {
      setInstalling(null);
    }
  };

  const shown = useMemo(
    () => filterTemplates(resource.data ?? [], query, filter, { area, stars }),
    [resource.data, query, filter, area, stars],
  );
  const open = resource.data?.find((template) => template.id === openId);

  const createFrom = async (template: WorkflowTemplate, answers: TemplateAnswers) => {
    setCreating(true);
    try {
      const doc = await instantiateTemplate(
        template.id,
        answers.name === template.name ? undefined : answers.name,
        answers.settings,
      );
      library.markUsed(template.id);
      invalidateErpResources(WORKFLOWS_KEY);
      toast.push(
        `${doc.name || template.name} created. It stays off until you turn it on.`,
        'success',
      );
      void navigate(erpModulePath('workflow', `canvas/${encodeURIComponent(doc.id)}`));
    } catch (err) {
      toast.push(errorMessage(err, 'Could not create a workflow from this template.'), 'error');
      setCreating(false);
    }
  };

  const saveDetails = async (template: WorkflowTemplate, details: TemplateDetails) => {
    setSaving(true);
    try {
      await updateTemplate(template, details);
      toast.push(`${details.name.trim()} saved.`, 'success');
      setEditing(null);
    } catch (err) {
      toast.push(errorMessage(err, 'Could not save the template.'), 'error');
    } finally {
      setSaving(false);
      invalidateErpResources(TEMPLATES_KEY);
    }
  };

  const remove = async (template: WorkflowTemplate) => {
    setSaving(true);
    try {
      await deleteTemplate(template.id);
      toast.push(`${template.name} was deleted.`, 'success');
      setDeleting(null);
    } catch (err) {
      toast.push(errorMessage(err, 'Could not delete the template.'), 'error');
    } finally {
      setSaving(false);
      invalidateErpResources(TEMPLATES_KEY);
    }
  };

  const itemProps = (template: WorkflowTemplate): TemplateItemProps => ({
    template,
    canUse,
    starred: stars.has(template.id),
    disabled: creating || saving,
    onOpen: () => setOpenId(template.id),
    onStar: (on) => library.setStar(template.id, on),
    ...(canEdit && template.source === 'company' ? { onEdit: () => setEditing(template) } : {}),
    ...(canDelete && template.source === 'company'
      ? { onDelete: () => setDeleting(template) }
      : {}),
    install:
      canInstall && template.source === 'platform'
        ? {
            installed: installed.data ? isInstalled(template, installed.data) : false,
            busy: installing === template.id,
            onInstall: () => void install(template),
          }
        : undefined,
  });

  const loadingFirst = resource.loading && !resource.data;
  const narrowed = Boolean(query.trim()) || filter !== 'all' || area !== '';
  const showAll = () => {
    setQuery('');
    setFilter('all');
    setArea('');
  };

  return (
    <ErpPage
      size="default"
      icon={LayoutTemplateIcon}
      eyebrow="Workflows"
      title="Templates"
      description="Start from a ready-made workflow, or install one from the LinearBits library into your workspace. See every step and set its values first. Using a template creates a copy you can change; it starts off."
      actions={
        <RefreshButton
          loading={resource.loading}
          onClick={resource.reload}
          updatedAt={resource.updatedAt}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Find templates"
          sticky
          print="params"
          start={
            <>
              <SearchField
                label="Search templates"
                printLabel="Search"
                value={query}
                onChange={setQuery}
                onClear={() => setQuery('')}
                className="w-full max-w-sm"
                slashFocus
              />
              <Segments<TemplateFilter>
                label="Template source"
                options={FILTERS}
                value={filter}
                onChange={setFilter}
              />
              <Select
                aria-label="Area"
                options={AREA_OPTIONS}
                value={area}
                onChange={(event) => setArea(event.target.value)}
                className="w-auto"
              />
            </>
          }
          end={
            <ViewToggle
              label="Template layout"
              options={VIEW_OPTIONS}
              value={view}
              onChange={setView}
            />
          }
        />
        {resource.error && resource.data && (
          <RefreshFailed
            quiet
            what="the latest templates"
            error={resource.error}
            onRetry={resource.reload}
          />
        )}
        {resource.error && !resource.data ? (
          <LoadFailed
            title="Templates could not be loaded"
            error={resource.error}
            onRetry={resource.reload}
          />
        ) : loadingFirst ? (
          <ErpGrid min={view === 'list' ? '100%' : '18rem'} aria-busy="true">
            {Array.from({ length: 6 }, (_, i) => (
              <Skeleton
                key={i}
                className={cn(RADIUS_SHELL, view === 'list' ? 'h-12' : 'h-40')}
                {...(i === 0 ? { ariaLabel: 'Loading templates' } : {})}
              />
            ))}
          </ErpGrid>
        ) : shown.length === 0 && narrowed ? (
          <NoMatches
            query={query}
            {...(query.trim() ? {} : { title: 'No template matches' })}
            hint="Try another word, source or area."
            onClear={showAll}
          />
        ) : shown.length === 0 ? (
          <EmptyStatePresentational
            icon={LayoutTemplateIcon}
            title="No templates yet"
            description="To add one, open a workflow and choose Save as template. It appears here next to the built-in ones."
          >
            <TextLink to={erpModulePath('workflow')}>Go to workflows</TextLink>
          </EmptyStatePresentational>
        ) : view === 'list' ? (
          <ul
            aria-label="Workflow templates"
            className={cn(
              RADIUS_SHELL,
              'm-0 list-none divide-y divide-edge border border-edge bg-panel p-0',
            )}
          >
            {shown.map((template) => (
              <TemplateRow key={template.id} {...itemProps(template)} />
            ))}
          </ul>
        ) : (
          <ErpGrid as="ul" min="18rem" label="Workflow templates">
            {shown.map((template) => (
              <TemplateCard key={template.id} {...itemProps(template)} />
            ))}
          </ErpGrid>
        )}
      </ErpStack>
      {open && (
        <TemplateUseSheet
          key={open.id}
          template={open}
          canUse={canUse}
          busy={creating}
          onClose={() => setOpenId('')}
          onCreate={(answers) => void createFrom(open, answers)}
        />
      )}
      {editing && (
        <TemplateDetailsSheet
          title="Edit template"
          submitLabel="Save changes"
          initial={{
            name: editing.name,
            description: editing.description,
            area: templateAreas(editing)[0] ?? '',
          }}
          busy={saving}
          onClose={() => setEditing(null)}
          onSave={(details) => void saveDetails(editing, details)}
        />
      )}
      <ConfirmDialog
        open={deleting !== null}
        title={`Delete ${deleting?.name ?? 'template'}?`}
        body="Nobody in your company can start from it any more. Workflows already made from it stay."
        confirmLabel="Delete template"
        busy={saving}
        onConfirm={() => {
          if (deleting) void remove(deleting);
        }}
        onClose={() => setDeleting(null)}
      />
    </ErpPage>
  );
}
