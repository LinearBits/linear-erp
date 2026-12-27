import { useMemo, useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import { LayoutGridIcon, LayoutTemplateIcon, ListIcon } from 'lucide-react';
import {
  chromeText,
  cn,
  EmptyStatePresentational,
  RADIUS_SHELL,
  Select,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
import { useTemplateLibrary } from '@/lib/templates';
import { workflowDesignerPath } from '@erp/components/automationPaths';
import { useModuleTitle } from '@erp/components/registryContext';
import { erpModulePath } from '@erp/erpPaths';
import { countOf, formatList } from '@erp/kit/format';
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
import { useAutomationCatalog } from '../lib/automationCatalog';
import {
  appsOff,
  filterTemplates,
  groupTemplates,
  templateNeeds,
  type ListedTemplate,
} from '../lib/templateNeeds';
import {
  deleteTemplate,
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

/** The templates of one app, as cards or as rows. */
function TemplateSection({
  title,
  label,
  count,
  view,
  children,
}: {
  readonly title: string;
  readonly label: string;
  readonly count: number;
  readonly view: TemplateView;
  readonly children: ReactNode;
}) {
  return (
    <section className="flex flex-col gap-2">
      <h2 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>
        {title} <span className="font-normal text-ink3 tabular-nums">{count}</span>
      </h2>
      {view === 'list' ? (
        <ul
          aria-label={label}
          className={cn(
            RADIUS_SHELL,
            'm-0 list-none divide-y divide-edge border border-edge bg-panel p-0',
          )}
        >
          {children}
        </ul>
      ) : (
        <ErpGrid as="ul" min="18rem" label={label}>
          {children}
        </ErpGrid>
      )}
    </section>
  );
}

const NO_TEMPLATES: readonly WorkflowTemplate[] = [];

/**
 * `/erp/workflow/templates`: ready-made workflows to start from, by app, for
 * the apps that are on. Each opens with its steps and its values to fill in,
 * then the new workflow in the designer.
 */
export default function TemplatesPage() {
  const navigate = useNavigate();
  const toast = useToast();
  const can = useErpCan();
  const appTitle = useModuleTitle();
  const resource = useErpResource(TEMPLATES_KEY, listTemplates);
  const catalog = useAutomationCatalog();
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

  const all = useMemo(
    () =>
      (resource.data ?? NO_TEMPLATES).map((template) => ({
        template,
        needs: templateNeeds(template, catalog.data),
      })),
    [catalog.data, resource.data],
  );
  const modules = catalog.data?.modules;
  const usable = useMemo(
    () => all.filter(({ needs }) => appsOff(needs, modules).length === 0),
    [all, modules],
  );
  const off = useMemo(
    () => [...new Set(all.flatMap(({ needs }) => appsOff(needs, modules)))].map(appTitle).sort(),
    [all, appTitle, modules],
  );
  const matching = useMemo(() => {
    const found = filterTemplates(usable, query, filter, appTitle).filter(
      ({ template }) =>
        (filter !== 'starred' || stars.has(template.id)) &&
        (!area || templateAreas(template).includes(area)),
    );
    return [
      ...found.filter(({ template }) => stars.has(template.id)),
      ...found.filter(({ template }) => !stars.has(template.id)),
    ];
  }, [appTitle, area, filter, query, stars, usable]);
  const groups = useMemo(() => groupTemplates(matching, appTitle), [appTitle, matching]);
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
      void navigate(workflowDesignerPath(doc.id));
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

  const itemProps = ({ template, needs }: ListedTemplate): TemplateItemProps => ({
    template,
    needs,
    appTitle,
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
      canInstall && template.source === 'platform' && installed.data
        ? {
            installed: isInstalled(template, installed.data),
            busy: installing === template.id,
            onInstall: () => void install(template),
          }
        : undefined,
  });

  const loadingFirst =
    (resource.loading && !resource.data) || (catalog.loading && !catalog.data && !catalog.error);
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
      description="Start from a ready-made workflow, or install one from the LinearBits library into your workspace. See every step and set its values first. You get a copy that you can change; it starts turned off."
      actions={
        <RefreshButton
          loading={resource.loading}
          onClick={() => {
            resource.reload();
            catalog.reload();
          }}
          updatedAt={resource.updatedAt}
        />
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Find templates"
          sticky
          stickyFrom="lg"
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
        {catalog.error && !catalog.data && resource.data && (
          <RefreshFailed
            quiet
            what="which apps are on, so every template is listed"
            error={catalog.error}
            onRetry={catalog.reload}
          />
        )}
        {installed.error && !installed.data && (
          <RefreshFailed
            quiet
            what="which templates are already in your workspace"
            error={installed.error}
            onRetry={installed.reload}
          />
        )}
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
        ) : groups.length === 0 && narrowed ? (
          <NoMatches
            query={query}
            {...(query.trim() ? {} : { title: 'No template matches' })}
            hint="Try another word, source or area."
            onClear={showAll}
          />
        ) : groups.length === 0 ? (
          <EmptyStatePresentational
            icon={LayoutTemplateIcon}
            title={off.length > 0 ? 'No templates for the apps that are on' : 'No templates yet'}
            description={
              off.length > 0
                ? `There are templates for ${formatList(off)}. They show here when their app is turned on.`
                : 'To add one, open a workflow and choose Save as template. It appears here next to the built-in ones.'
            }
          >
            <TextLink to={erpModulePath('workflow')}>Go to workflows</TextLink>
          </EmptyStatePresentational>
        ) : (
          groups.map(({ app, title, templates }) => (
            <TemplateSection
              key={app || 'any'}
              title={title}
              label={app ? `Templates for ${title}` : 'Templates for any app'}
              count={templates.length}
              view={view}
            >
              {templates.map((listed) => {
                const Item = view === 'list' ? TemplateRow : TemplateCard;
                return <Item key={listed.template.id} {...itemProps(listed)} />;
              })}
            </TemplateSection>
          ))
        )}
        {!loadingFirst && groups.length > 0 && off.length > 0 && (
          <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
            {`${countOf(all.length - usable.length, 'template')} for ${formatList(off)} ${
              all.length - usable.length === 1 ? 'is' : 'are'
            } not shown, because the app is turned off.`}
          </p>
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
