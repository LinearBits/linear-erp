import { useMemo, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { LayoutGridIcon, LayoutTemplateIcon, ListIcon } from 'lucide-react';
import { cn, EmptyStatePresentational, RADIUS_SHELL, Skeleton, useToast } from '@linearbits/sdk/ui';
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
  filterTemplates,
  instantiateTemplate,
  listTemplates,
  TEMPLATES_KEY,
  type TemplateFilter,
  type WorkflowTemplate,
} from '../lib/templates';
import { errorMessage, WORKFLOWS_KEY } from '../lib/workflowApi';
import { TextLink } from '../components/links';
import { TemplateCard, TemplateRow, type TemplateItemProps } from '../components/TemplateItems';

const FILTERS: readonly { readonly value: TemplateFilter; readonly label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'builtin', label: 'Built in' },
  { value: 'library', label: 'LinearBits library' },
  { value: 'own', label: 'Your organization' },
];
const FILTER_VALUES: readonly TemplateFilter[] = FILTERS.map((f) => f.value);

type TemplateView = 'cards' | 'list';
const VIEWS: readonly TemplateView[] = ['cards', 'list'];
const VIEW_OPTIONS: readonly ViewToggleOption<TemplateView>[] = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'list', label: 'List', icon: ListIcon },
];

/** `/erp/workflow/templates`: starters to build a workflow from, opened in the designer. */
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
  const [using, setUsing] = useState<string | null>(null);
  const [installing, setInstalling] = useState<string | null>(null);
  const canUse = can('workflows:create');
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
    () => filterTemplates(resource.data ?? [], query, filter),
    [resource.data, query, filter],
  );

  const applyTemplate = async (template: WorkflowTemplate) => {
    setUsing(template.id);
    try {
      const doc = await instantiateTemplate(template.id);
      invalidateErpResources(WORKFLOWS_KEY);
      toast.push(
        `${doc.name || template.name} created. It stays off until you turn it on.`,
        'success',
      );
      void navigate(erpModulePath('workflow', `canvas/${encodeURIComponent(doc.id)}`));
    } catch (err) {
      toast.push(errorMessage(err, 'Could not create a workflow from this template.'), 'error');
      setUsing(null);
    }
  };

  const itemProps = (template: WorkflowTemplate): TemplateItemProps => ({
    template,
    canUse,
    busy: using === template.id,
    disabled: using !== null,
    onUse: () => void applyTemplate(template),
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
  const narrowed = Boolean(query.trim()) || filter !== 'all';
  const showAll = () => {
    setQuery('');
    setFilter('all');
  };

  return (
    <ErpPage
      size="default"
      icon={LayoutTemplateIcon}
      eyebrow="Workflows"
      title="Templates"
      description="Start from a ready-made workflow, or install one from the LinearBits library into your workspace. Using a template creates a copy you can change; it starts off."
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
            {...(query.trim() ? {} : { title: 'No template comes from this source' })}
            hint="Try another word or source."
            onClear={showAll}
          />
        ) : shown.length === 0 ? (
          <EmptyStatePresentational
            icon={LayoutTemplateIcon}
            title="No templates yet"
            description="Templates your organization saves appear here, next to the built-in ones."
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
    </ErpPage>
  );
}
