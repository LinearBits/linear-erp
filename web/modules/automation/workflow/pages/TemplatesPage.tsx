import { useMemo, useState, type ReactNode } from 'react';
import { useNavigate } from 'react-router-dom';
import { LayoutGridIcon, LayoutTemplateIcon, ListIcon } from 'lucide-react';
import {
  chromeText,
  cn,
  EmptyStatePresentational,
  RADIUS_SHELL,
  Skeleton,
  useToast,
} from '@linearbits/sdk/ui';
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
  listTemplates,
  TEMPLATES_KEY,
  type TemplateFilter,
  type WorkflowTemplate,
} from '../lib/templates';
import { errorMessage } from '../lib/workflowApi';
import { TextLink } from '../components/links';
import { TemplateCard, TemplateRow, type TemplateItemProps } from '../components/TemplateItems';
import { UseTemplateSheet } from './UseTemplateSheet';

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

/** `/erp/workflow/templates`: ready-made workflows to start from, by app, for the apps that are on. */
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
  const [using, setUsing] = useState<ListedTemplate | null>(null);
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
  const groups = useMemo(
    () => groupTemplates(filterTemplates(usable, query, filter, appTitle), appTitle),
    [appTitle, filter, query, usable],
  );

  const itemProps = ({ template, needs }: ListedTemplate): TemplateItemProps => ({
    template,
    needs,
    appTitle,
    canUse,
    onUse: () => setUsing({ template, needs }),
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
      description="Start from a ready-made workflow. You get a copy that you can change; it starts turned off."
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
            {...(query.trim() ? {} : { title: 'No template comes from this source' })}
            hint="Try another word or source."
            onClear={showAll}
          />
        ) : groups.length === 0 ? (
          <EmptyStatePresentational
            icon={LayoutTemplateIcon}
            title={off.length > 0 ? 'No templates for the apps that are on' : 'No templates yet'}
            description={
              off.length > 0
                ? `There are templates for ${formatList(off)}. They show here when their app is turned on.`
                : 'Templates your organization saves appear here, next to the built-in ones.'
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
      {using && (
        <UseTemplateSheet
          key={using.template.id}
          listed={using}
          appTitle={appTitle}
          onCreated={(id) => void navigate(workflowDesignerPath(id))}
          onClose={() => setUsing(null)}
        />
      )}
    </ErpPage>
  );
}
