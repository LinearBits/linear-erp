import { useEffect, useMemo, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import {
  CopyIcon,
  EyeIcon,
  LayoutDashboardIcon,
  LayoutTemplateIcon,
  LayersIcon,
  PencilIcon,
  PlusIcon,
  Trash2Icon,
  Wand2Icon,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, focusRing, useToast } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpCompanyId, useErpSession } from '@erp/hooks/useErpSession';
import { erpModulePath } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { ErpPage } from '@erp/components/ErpPage';
import { KpiRow, LoadFailed, SearchField, noMatchesEmpty } from '@erp/components/HubParts';
import { NewButton } from '@erp/components/NewButton';
import {
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpToolbar,
  focusSectionHeading,
  SplitView,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { useListCursor } from '@erp/components/pageKeys';
import { ConfirmDialog } from '@erp/components/Sheet';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import {
  DASHBOARD_SURFACE_CHOICES,
  DASHBOARD_SURFACES,
  WIDGET_TYPES_FALLBACK,
  buildDashboardTemplateLayout,
  widgetSizeLabel,
  deleteRemoteWidgetInstance,
  listRemoteDashboardTemplates,
  listRemoteWidgetInstances,
  listRemoteWidgetTypes,
  moduleCodeForSurface,
  saveRemoteWidgetInstance,
  widgetBuilderPath,
  widgetCategoryLabel,
  type DashboardTemplateRecord,
  type WidgetInstanceRecord,
} from '../lib/dashboardDesigner';
import { parseDashboardLayout } from '../lib/dashboardLayout';
import { useDashboardLayout } from '../hooks/useDashboardLayout';
import { SelectField } from '../components/SelectField';
import { EMPTY_TEMPLATE_DRAFTS, TemplatesInspector } from '../components/TemplatesInspector';
import { useWidgetPreview, WidgetPreviewSheet } from '../components/WidgetPreviewSheet';

/** A figure whose read failed or has not answered yet. */
const NOT_KNOWN = '—';

const SURFACE_KEYS = DASHBOARD_SURFACES.map((surface) => surface.key);
const POOL_DOM_ID = 'widget-pool';

export default function DashboardDesignerPage() {
  const session = useErpSession();
  const can = useErpCan();
  const toast = useToast();
  const canConfigure = can('settings:configure');
  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  const companyId = useErpCompanyId();
  const company = companyId ? { company_id: companyId } : {};

  const [dashboardKey, setDashboardKey] = useQueryParam('dashboard', 'main', {
    allowed: SURFACE_KEYS,
  });
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [search, setSearch] = useState('');
  const [visibility, setVisibility] = useState('');
  const [scope, setScope] = useState('');
  const [removing, setRemoving] = useState<WidgetInstanceRecord | null>(null);
  const focusPoolAfterRemove = useRef(false);
  const [templateDrafts, setTemplateDrafts] = useState(EMPTY_TEMPLATE_DRAFTS);
  const [mainLayout, updateMainLayout] = useDashboardLayout();
  const preview = useWidgetPreview(tenantId, companyId);

  const moduleCode = moduleCodeForSurface(dashboardKey);

  const widgetTypes = useErpResource(
    tenantId ? `dashboard:designer:types:${tenantId}:${moduleCode ?? 'all'}` : null,
    (signal) => listRemoteWidgetTypes(tenantId, moduleCode, signal),
  );
  const pool = useErpResource(
    tenantId ? `dashboard:designer:pool:${tenantId}:${companyId ?? ''}:${dashboardKey}` : null,
    (signal) => listRemoteWidgetInstances(tenantId, companyId, dashboardKey, signal),
  );
  const templates = useErpResource(
    tenantId ? `dashboard:designer:templates:${tenantId}:${companyId ?? ''}:${dashboardKey}` : null,
    (signal) => listRemoteDashboardTemplates(tenantId, companyId, dashboardKey, signal),
  );

  const typesList = widgetTypes.data?.length ? widgetTypes.data : WIDGET_TYPES_FALLBACK;
  const instances = useMemo(() => pool.data ?? [], [pool.data]);
  const templateList: readonly DashboardTemplateRecord[] = templates.data ?? [];
  const poolKnown = pool.data !== undefined;
  const templatesKnown = templates.data !== undefined;

  const scopeMatches = (rowCompanyId?: string) => (rowCompanyId ?? '') === (companyId ?? '');

  const visibleCount = useMemo(
    () => instances.filter((i) => i.is_visible_default).length,
    [instances],
  );

  const typeTitle = (key: string) =>
    typesList.find((option) => option.type === key)?.title ?? humanize(key);
  const matches = matchTerms(search);
  const visible = instances.filter(
    (row) =>
      (!scope || scope === (row.company_id ? 'company' : 'workspace')) &&
      (!visibility || visibility === (row.is_visible_default ? 'shown' : 'catalog')) &&
      matches(row.title, typeTitle(row.widget_type_key), widgetSizeLabel(row.default_size)),
  );
  const clearFilters = () => {
    setSearch('');
    setVisibility('');
    setScope('');
  };
  const { activeKey } = useListCursor(visible, (row) => row.id, {
    onOpen: (row) => void preview.open(row),
  });

  // The removed row's button took focus with it: land on the pool's heading, after the dialog hands focus back.
  useEffect(() => {
    if (removing !== null || !focusPoolAfterRemove.current) return;
    focusPoolAfterRemove.current = false;
    focusSectionHeading(POOL_DOM_ID);
  }, [removing]);

  const refreshAll = () => {
    invalidateErpResources('dashboard:designer:');
  };

  const currentTemplateLayout = useMemo(
    () =>
      buildDashboardTemplateLayout(
        dashboardKey,
        instances,
        dashboardKey === 'main' ? mainLayout : undefined,
      ),
    [dashboardKey, instances, mainLayout],
  );

  const handleApplyTemplate = async (template: DashboardTemplateRecord) => {
    const raw = template.layout as Readonly<Record<string, unknown>> | undefined;
    if (!raw || typeof raw !== 'object') return;
    if (dashboardKey === 'main' && (raw['order'] || raw['hidden'] || raw['sizes'])) {
      updateMainLayout(() => parseDashboardLayout(JSON.stringify(raw)));
    }
    const rawWidgets = Array.isArray(raw['widgets']) ? raw['widgets'] : [];
    if (canConfigure && rawWidgets.length > 0 && instances.length > 0) {
      const savedById = new Map<string, { default_size?: string; is_visible_default?: boolean }>();
      for (const item of rawWidgets) {
        if (typeof item === 'object' && item !== null && typeof item['id'] === 'string') {
          savedById.set(item['id'], {
            ...(typeof item['default_size'] === 'string'
              ? { default_size: item['default_size'] }
              : {}),
            ...(typeof item['is_visible_default'] === 'boolean'
              ? { is_visible_default: item['is_visible_default'] }
              : {}),
          });
        }
      }
      const updates = instances.filter((inst) => {
        if (!scopeMatches(inst.company_id)) return false;
        const spec = savedById.get(inst.id);
        if (!spec) return false;
        const nextVisible = spec.is_visible_default ?? inst.is_visible_default;
        const nextSize = spec.default_size ?? inst.default_size;
        return nextVisible !== inst.is_visible_default || nextSize !== inst.default_size;
      });
      await Promise.all(
        updates.map((inst) => {
          const spec = savedById.get(inst.id)!;
          return saveRemoteWidgetInstance({
            tenant_id: tenantId,
            ...company,
            id: inst.id,
            dashboard_key: inst.dashboard_key,
            widget_type_key: inst.widget_type_key,
            title: inst.title,
            config: inst.config,
            default_size: spec.default_size ?? inst.default_size ?? 'md',
            is_visible_default: spec.is_visible_default ?? inst.is_visible_default,
            ...(inst.drill_down ? { drill_down: inst.drill_down } : {}),
          });
        }),
      );
      if (updates.length > 0) {
        invalidateErpResources('dashboard:');
      }
    }
  };

  const removeWidget = async (inst: WidgetInstanceRecord) => {
    if (!canConfigure || !scopeMatches(inst.company_id)) {
      setRemoving(null);
      return;
    }
    setDeletingId(inst.id);
    try {
      await deleteRemoteWidgetInstance({ tenant_id: tenantId, ...company, id: inst.id });
      toast.push(`Removed "${inst.title}"`, 'success');
      focusPoolAfterRemove.current = true;
      invalidateErpResources('dashboard:');
    } catch (err) {
      toast.push(
        err instanceof Error ? err.message : 'Could not remove the widget. Try again.',
        'error',
      );
    } finally {
      setDeletingId(null);
      setRemoving(null);
    }
  };

  const poolColumns: readonly DataTableColumn<WidgetInstanceRecord>[] = [
    {
      key: 'title',
      header: 'Widget',
      render: (inst) => (
        <div>
          <p className="font-medium text-ink">{inst.title}</p>
          <p className={cn(chromeText.xs, 'text-ink3')}>
            {typeTitle(inst.widget_type_key)} · {widgetSizeLabel(inst.default_size)}
          </p>
        </div>
      ),
    },
    {
      key: 'scope',
      header: 'Scope',
      render: (inst) => (
        <Chip tone={scopeMatches(inst.company_id) ? 'good' : 'muted'} icon={null}>
          {inst.company_id ? 'Company' : 'Workspace'}
        </Chip>
      ),
    },
    {
      key: 'visibility',
      header: 'Default',
      render: (inst) => (
        <Chip tone={inst.is_visible_default ? 'accent' : 'muted'} icon={null}>
          {inst.is_visible_default ? 'Shown' : 'Catalog'}
        </Chip>
      ),
    },
    {
      key: 'actions',
      header: 'Actions',
      headerHidden: true,
      align: 'right',
      render: (inst) => (
        <div className="flex flex-wrap justify-end gap-1.5">
          <Btn
            size="xs"
            variant="ghost"
            icon={<EyeIcon className="size-3" />}
            onClick={() => void preview.open(inst)}
          >
            Preview
          </Btn>
          {canConfigure && scopeMatches(inst.company_id) && (
            <>
              <ButtonLink
                size="xs"
                to={widgetBuilderPath(dashboardKey, { instance: inst.id })}
                icon={<PencilIcon aria-hidden="true" className="size-3" />}
              >
                Edit
              </ButtonLink>
              <ButtonLink
                size="xs"
                to={widgetBuilderPath(dashboardKey, { copy: inst.id })}
                icon={<CopyIcon aria-hidden="true" className="size-3" />}
              >
                Duplicate
              </ButtonLink>
              <Btn
                size="xs"
                variant="danger"
                icon={<Trash2Icon className="size-3" />}
                disabled={deletingId === inst.id}
                onClick={() => setRemoving(inst)}
              >
                Remove
              </Btn>
            </>
          )}
        </div>
      ),
    },
  ];

  return (
    <ErpPage
      size="full"
      icon={LayoutDashboardIcon}
      eyebrow="Dashboard"
      title="Dashboard designer"
      description="Configure custom widget pools, dashboard templates, and default layouts by role across every ERP surface."
      actions={
        <>
          <RefreshButton
            loading={pool.loading || templates.loading}
            onClick={refreshAll}
            updatedAt={[pool.updatedAt, templates.updatedAt]}
          />
          <ButtonLink
            to={`${erpModulePath('dashboard')}?templates=1`}
            icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
          >
            Ready dashboards
          </ButtonLink>
          {canConfigure && <NewButton noun="widget" to={widgetBuilderPath(dashboardKey)} />}
        </>
      }
    >
      <ErpStack>
        <ErpToolbar
          label="Designer controls"
          start={
            <label className="flex min-w-0 items-center gap-2">
              <span className={cn(chromeText.xs, 'font-medium text-ink3')}>Surface</span>
              <SelectField
                label="Dashboard surface"
                hideLabel
                value={dashboardKey}
                onChange={(key) => {
                  clearFilters();
                  setDashboardKey(key, { push: true });
                }}
                options={DASHBOARD_SURFACE_CHOICES}
                className="h-8 w-52"
              />
            </label>
          }
        />

        {tenantId && pool.data === undefined && !pool.error ? (
          <KpiStripSkeleton count={4} />
        ) : (
          <KpiRow label="Designer summary" busy={pool.loading || templates.loading}>
            <StatTile
              label="Surface"
              value={DASHBOARD_SURFACES.find((s) => s.key === dashboardKey)?.label ?? dashboardKey}
            />
            <StatTile
              label="Custom widgets"
              value={poolKnown ? formatCount(instances.length) : NOT_KNOWN}
            />
            <StatTile
              label="Visible by default"
              value={poolKnown ? formatCount(visibleCount) : NOT_KNOWN}
              tone={poolKnown ? 'good' : 'neutral'}
            />
            <StatTile
              label="Saved templates"
              value={templatesKnown ? formatCount(templateList.length) : NOT_KNOWN}
            />
          </KpiRow>
        )}

        <SplitView
          inspectorTitle="Templates & roles"
          inspectorResetKeys={[dashboardKey]}
          inspector={
            <TemplatesInspector
              tenantId={tenantId}
              companyId={companyId}
              dashboardKey={dashboardKey}
              canConfigure={canConfigure}
              templates={templates.data}
              error={templates.error}
              onRetry={templates.reload}
              drafts={templateDrafts}
              onDraftsChange={setTemplateDrafts}
              currentLayout={currentTemplateLayout as unknown as Readonly<Record<string, unknown>>}
              onApplyTemplate={handleApplyTemplate}
            />
          }
        >
          <ErpStack>
            <ErpSection
              title="Widget catalog"
              description="The widget types this surface offers; build one to add it to the pool."
              count={typesList.length}
              padded
              landmark
              resetKeys={[dashboardKey]}
            >
              <ErpGrid as="ul" min="14rem" label="Widget types">
                {typesList.map((wt) => (
                  <li
                    key={wt.type}
                    className="flex flex-col justify-between gap-2 rounded-[var(--radius)] border border-edge bg-panel2/40 p-[var(--erp-panel-pad,0.75rem)]"
                  >
                    <div>
                      <div className="flex items-center justify-between gap-2">
                        <span className={cn(chromeText.sm, 'font-medium text-ink')}>
                          {wt.title}
                        </span>
                        <Chip tone="muted" icon={null}>
                          {widgetCategoryLabel(wt.category)}
                        </Chip>
                      </div>
                      <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>{wt.description}</p>
                    </div>
                    {canConfigure && (
                      <Link
                        to={widgetBuilderPath(dashboardKey, { type: wt.type })}
                        className={cn(
                          chromeText.xs,
                          focusRing,
                          'inline-flex items-center gap-1 self-start rounded-[calc(var(--radius)-2px)] font-medium text-[var(--eh-ink)] hover:underline',
                        )}
                      >
                        <PlusIcon aria-hidden="true" className="size-3" />
                        Build {wt.title}
                      </Link>
                    )}
                  </li>
                ))}
              </ErpGrid>
            </ErpSection>

            <ErpSection
              title="Custom widget pool"
              description="Widgets saved for this surface; shown ones appear for everyone until they hide them."
              count={poolKnown ? instances.length : undefined}
              landmark
              domId={POOL_DOM_ID}
              resetKeys={[dashboardKey]}
            >
              {instances.length > 0 && (
                <ErpToolbar
                  label="Filter widget pool"
                  start={
                    <>
                      <SearchField
                        label="Search widgets"
                        placeholder="Title, type or size"
                        value={search}
                        onChange={setSearch}
                        onClear={() => setSearch('')}
                        className="w-56 max-w-full"
                        slashFocus
                      />
                      <SelectField
                        label="Default visibility"
                        hideLabel
                        value={visibility}
                        onChange={setVisibility}
                        options={[
                          { value: '', label: 'All visibility' },
                          { value: 'shown', label: 'Shown by default' },
                          { value: 'catalog', label: 'Catalog only' },
                        ]}
                      />
                      <SelectField
                        label="Widget scope"
                        hideLabel
                        value={scope}
                        onChange={setScope}
                        options={[
                          { value: '', label: 'All scopes' },
                          { value: 'company', label: 'Company' },
                          { value: 'workspace', label: 'Workspace' },
                        ]}
                      />
                    </>
                  }
                  end={
                    <span role="status" className={cn(chromeText.xs, 'text-ink2')}>
                      {formatCount(visible.length)} of {formatCount(instances.length)} widgets
                    </span>
                  }
                />
              )}
              {pool.data && pool.lastError && (
                <RefreshFailed
                  quiet
                  what="the latest widgets"
                  error={pool.lastError}
                  onRetry={pool.reload}
                />
              )}
              {pool.error && !pool.data ? (
                <LoadFailed
                  title="Could not load the widget pool"
                  error={pool.error}
                  onRetry={pool.reload}
                  bare
                />
              ) : (
                <DataTable
                  label="Custom widget pool"
                  columns={poolColumns}
                  rows={visible}
                  rowKey={(row) => row.id}
                  loading={pool.loading}
                  onRowActivate={(row) => void preview.open(row)}
                  activeKey={activeKey}
                  empty={
                    instances.length
                      ? noMatchesEmpty({ query: search, onClear: clearFilters })
                      : {
                          icon: <LayersIcon />,
                          title: 'No custom widgets on this surface',
                          hint: 'Use Widget builder to compose KPI tiles, time-series charts, entity lists, or quick links.',
                          ...(canConfigure && {
                            action: (
                              <ButtonLink
                                to={widgetBuilderPath(dashboardKey)}
                                icon={<Wand2Icon aria-hidden="true" className="size-3.5" />}
                              >
                                Open the widget builder
                              </ButtonLink>
                            ),
                          }),
                        }
                  }
                />
              )}
            </ErpSection>
          </ErpStack>
        </SplitView>
      </ErpStack>

      <WidgetPreviewSheet
        preview={preview.preview}
        onRetry={(target) => void preview.open(target)}
        onClose={preview.close}
      />
      <ConfirmDialog
        open={removing !== null}
        title={removing ? `Remove "${removing.title}"?` : 'Remove widget?'}
        body="It leaves this surface's pool and disappears from every dashboard that shows it. This cannot be undone."
        confirmLabel="Remove widget"
        busy={deletingId !== null}
        onConfirm={() => {
          if (removing) void removeWidget(removing);
        }}
        onClose={() => setRemoving(null)}
      />
    </ErpPage>
  );
}
