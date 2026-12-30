import { erpModulePath } from '@erp/erpPaths';
import { callErpFunction } from '@erp-platform/api/client';
import {
  DASHBOARD_SURFACES,
  WIDGET_ENTITY_OPTIONS,
  WIDGET_PAGE_OPTIONS,
  WIDGET_PERIOD_OPTIONS,
  buildDashboardTemplateLayout,
  designerPath,
  isNavigationWidgetType,
  queryRemoteWidgetData,
  queryRemoteWidgetsBatch,
  resolveRemoteDashboard,
  type DashboardSurfaceOption,
  type DashboardTemplateLayout,
  type DashboardTemplateRecord,
  type RemoteWidgetBatchItem,
  type RemoteWidgetBatchResult,
  type WidgetInstanceRecord,
} from '@erp/kit/customWidgets';

export {
  DASHBOARD_SURFACES,
  WIDGET_ENTITY_OPTIONS,
  WIDGET_PAGE_OPTIONS,
  WIDGET_PERIOD_OPTIONS,
  buildDashboardTemplateLayout,
  designerPath,
  isNavigationWidgetType,
  queryRemoteWidgetData,
  queryRemoteWidgetsBatch,
  resolveRemoteDashboard,
  type DashboardSurfaceOption,
  type DashboardTemplateLayout,
  type DashboardTemplateRecord,
  type RemoteWidgetBatchItem,
  type RemoteWidgetBatchResult,
  type WidgetInstanceRecord,
};

/** The surfaces as select options. */
export const DASHBOARD_SURFACE_CHOICES: readonly {
  readonly value: string;
  readonly label: string;
}[] = DASHBOARD_SURFACES.map((surface) => ({ value: surface.key, label: surface.label }));

export const WIDGET_SIZE_CHOICES: readonly {
  readonly value: string;
  readonly label: string;
}[] = [
  { value: 'sm', label: 'Compact (1 column)' },
  { value: 'md', label: 'Medium (2 columns)' },
  { value: 'lg', label: 'Wide (3 columns)' },
  { value: 'full', label: 'Full row' },
];

export function widgetSizeLabel(size: string | undefined): string {
  const choice = WIDGET_SIZE_CHOICES.find((option) => option.value === (size || 'md'));
  return choice?.label ?? 'Medium (2 columns)';
}

export const WIDGET_TYPES_FALLBACK: readonly WidgetTypeOption[] = [
  {
    type: 'kpi-metric',
    title: 'Single KPI metric',
    description: 'Headline count, sum, or average from any entity.',
    category: 'KPIs',
    default_size: 'sm',
  },
  {
    type: 'kpi-grid',
    title: 'Multi-metric strip',
    description: 'Side-by-side summary metrics for one surface.',
    category: 'KPIs',
    default_size: 'lg',
  },
  {
    type: 'chart-timeseries',
    title: 'Time-series chart',
    description: 'Line or bar trend grouped over calendar days.',
    category: 'Charts',
    default_size: 'lg',
  },
  {
    type: 'entity-list',
    title: 'Entity list',
    description: 'Compact table of recent records from an entity.',
    category: 'Lists',
    default_size: 'md',
  },
  {
    type: 'pivot-chart',
    title: 'Pivot breakdown',
    description: 'Aggregate comparison across categories or statuses.',
    category: 'Charts',
    default_size: 'md',
  },
  {
    type: 'alert-list',
    title: 'Attention alert list',
    description: 'Records matching alert statuses needing follow-up.',
    category: 'Attention',
    default_size: 'md',
  },
  {
    type: 'quick-links',
    title: 'Quick links',
    description: 'Shortcut buttons to frequently opened ERP pages.',
    category: 'Navigation',
    default_size: 'sm',
  },
  {
    type: 'nav-cards',
    title: 'Navigation cards',
    description: 'Descriptive directory cards linking into workflows.',
    category: 'Navigation',
    default_size: 'md',
  },
];

const WIDGET_CATEGORY_LABELS: Readonly<Record<string, string>> = {
  kpi: 'KPIs',
  chart: 'Charts',
  table: 'Lists',
  nav: 'Navigation',
  custom: 'Custom',
};

/** A widget type's category as the catalog shows it ("kpi" → "KPIs"). */
export const widgetCategoryLabel = (category: string): string =>
  WIDGET_CATEGORY_LABELS[category.toLowerCase()] ?? category;

/** The records a widget may query: the API's dashboard-safe entities. */
export interface WidgetTypeOption {
  readonly type: string;
  readonly title: string;
  readonly description: string;
  readonly category: string;
  readonly default_size: string;
  readonly module_code?: string | undefined;
}

export function moduleCodeForSurface(dashboardKey: string): string | undefined {
  return DASHBOARD_SURFACES.find((s) => s.key === dashboardKey)?.moduleCode;
}

/** The widget builder for a surface: editing an instance, or starting from a type or a ready widget. */
export function widgetBuilderPath(
  dashboardKey: string,
  extra: {
    readonly instance?: string;
    readonly copy?: string;
    readonly type?: string;
    readonly preset?: string;
  } = {},
): string {
  let path = `${erpModulePath('dashboard', 'widget-builder')}?dashboard=${encodeURIComponent(dashboardKey)}`;
  if (extra.instance) path += `&instance=${encodeURIComponent(extra.instance)}`;
  else if (extra.copy) path += `&copy=${encodeURIComponent(extra.copy)}`;
  if (extra.type) path += `&type=${encodeURIComponent(extra.type)}`;
  if (extra.preset) path += `&preset=${encodeURIComponent(extra.preset)}`;
  return path;
}

export async function listRemoteWidgetTypes(
  tenantId: string,
  moduleCode: string | undefined,
  signal?: AbortSignal,
): Promise<readonly WidgetTypeOption[]> {
  const res = await callErpFunction<{ readonly types?: readonly WidgetTypeOption[] } | null>(
    'listWidgetTypes',
    { tenant_id: tenantId, ...(moduleCode ? { module_code: moduleCode } : {}) },
    signal,
  );
  return Array.isArray(res?.types) ? res.types : [];
}

export async function listRemoteDashboardTemplates(
  tenantId: string,
  companyId: string | undefined,
  dashboardKey: string | undefined,
  signal?: AbortSignal,
): Promise<readonly DashboardTemplateRecord[]> {
  const res = await callErpFunction<{
    readonly templates?: readonly DashboardTemplateRecord[];
  } | null>(
    'listDashboardTemplates',
    {
      tenant_id: tenantId,
      ...(companyId ? { company_id: companyId } : {}),
      ...(dashboardKey ? { dashboard_key: dashboardKey } : {}),
    },
    signal,
  );
  return Array.isArray(res?.templates) ? res.templates : [];
}

export async function listRemoteWidgetInstances(
  tenantId: string,
  companyId: string | undefined,
  dashboardKey: string | undefined,
  signal?: AbortSignal,
): Promise<readonly WidgetInstanceRecord[]> {
  const res = await callErpFunction<{
    readonly instances?: readonly WidgetInstanceRecord[];
  } | null>(
    'listWidgetInstances',
    {
      tenant_id: tenantId,
      ...(companyId ? { company_id: companyId } : {}),
      ...(dashboardKey ? { dashboard_key: dashboardKey } : {}),
    },
    signal,
  );
  return Array.isArray(res?.instances) ? res.instances : [];
}

export async function saveRemoteWidgetInstance(payload: {
  readonly tenant_id: string;
  readonly company_id?: string | undefined;
  readonly id?: string | undefined;
  readonly dashboard_key: string;
  readonly widget_type_key: string;
  readonly title: string;
  readonly config: Readonly<Record<string, unknown>>;
  readonly default_size?: string | undefined;
  readonly is_visible_default?: boolean | undefined;
  readonly drill_down?: Readonly<Record<string, unknown>> | undefined;
}): Promise<string> {
  const res = await callErpFunction<{ readonly id?: string } | null>('saveWidgetInstance', payload);
  return res?.id ?? '';
}

export async function deleteRemoteWidgetInstance(payload: {
  readonly tenant_id: string;
  readonly company_id?: string | undefined;
  readonly id: string;
}): Promise<void> {
  await callErpFunction('deleteWidgetInstance', payload);
}

export async function saveRemoteDashboardTemplate(payload: {
  readonly tenant_id: string;
  readonly company_id?: string | undefined;
  readonly dashboard_key: string;
  readonly label: string;
  readonly scope?: string | undefined;
  readonly is_default?: boolean | undefined;
  readonly layout?: DashboardTemplateLayout | Readonly<Record<string, unknown>> | undefined;
}): Promise<string> {
  const res = await callErpFunction<{ readonly id?: string } | null>(
    'saveDashboardTemplate',
    payload,
  );
  return res?.id ?? '';
}

export async function assignRemoteDashboardToRole(payload: {
  readonly tenant_id: string;
  readonly company_id?: string | undefined;
  readonly dashboard_key: string;
  readonly role_id: string;
  readonly template_id?: string | undefined;
  readonly label?: string | undefined;
  readonly is_default: boolean;
  readonly layout?: DashboardTemplateLayout | Readonly<Record<string, unknown>> | undefined;
}): Promise<string> {
  const res = await callErpFunction<{ readonly id?: string } | null>(
    'assignDashboardToRole',
    payload,
  );
  return res?.id ?? '';
}
