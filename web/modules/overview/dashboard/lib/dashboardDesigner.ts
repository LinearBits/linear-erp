import { erpModulePath } from '@erp/erpPaths';
import { callErpFunction } from '@erp-platform/api/client';

export interface DashboardSurfaceOption {
  readonly key: string;
  readonly label: string;
  readonly moduleCode?: string | undefined;
}

export const DASHBOARD_SURFACES: readonly DashboardSurfaceOption[] = [
  { key: 'main', label: 'Main overview' },
  { key: 'sales', label: 'Sales & Orders', moduleCode: 'sales' },
  { key: 'finance', label: 'Accounting & Finance', moduleCode: 'accounting' },
  { key: 'inventory', label: 'Inventory & Stock', moduleCode: 'inventory' },
  { key: 'pos', label: 'Point of Sale', moduleCode: 'pos' },
  { key: 'hr', label: 'People & HR', moduleCode: 'hr' },
  { key: 'reports', label: 'Reports & Analytics', moduleCode: 'reports' },
  { key: 'collaboration', label: 'Collaboration', moduleCode: 'collaboration' },
  { key: 'operations', label: 'Operations', moduleCode: 'operations' },
];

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
export const WIDGET_ENTITY_OPTIONS: readonly { readonly value: string; readonly label: string }[] =
  [
    { value: 'Sale', label: 'Sales' },
    { value: 'SaleItem', label: 'Sale lines' },
    { value: 'Invoice', label: 'Invoices' },
    { value: 'PurchaseOrder', label: 'Purchase orders' },
    { value: 'Customer', label: 'Customers' },
    { value: 'Vendor', label: 'Suppliers' },
    { value: 'Product', label: 'Products' },
    { value: 'StockLevel', label: 'Stock levels' },
    { value: 'JournalEntry', label: 'Journal entries' },
  ];

/** The windows a query-backed widget may cover. */
export const WIDGET_PERIOD_OPTIONS: readonly { readonly value: string; readonly label: string }[] =
  [
    { value: 'today', label: 'Today' },
    { value: '7d', label: '7 days' },
    { value: '30d', label: '30 days' },
    { value: '90d', label: '90 days' },
    { value: '1y', label: '1 year' },
  ];

export const WIDGET_PAGE_OPTIONS = [
  { key: 'Dashboard', label: 'Dashboard overview', module: 'dashboard', page: '' },
  { key: 'Sales', label: 'Sales orders', module: 'sales', page: 'orders' },
  { key: 'Invoices', label: 'Sales invoices', module: 'sales', page: 'invoices' },
  { key: 'Pos', label: 'Point of sale', module: 'pos', page: 'sell' },
  { key: 'Inventory', label: 'Stock levels', module: 'inventory', page: 'stock' },
  { key: 'Customers', label: 'Customers hub', module: 'customers', page: '' },
  { key: 'Finance', label: 'Finance overview', module: 'finance', page: '' },
  { key: 'Reports', label: 'Reports hub', module: 'reports', page: '' },
  { key: 'Settings', label: 'Workspace settings', module: 'settings', page: '' },
  { key: 'Advisors', label: 'Advisors', module: 'dashboard', page: 'advisors' },
] as const;

export interface WidgetTypeOption {
  readonly type: string;
  readonly title: string;
  readonly description: string;
  readonly category: string;
  readonly default_size: string;
  readonly module_code?: string | undefined;
}

export interface DashboardTemplateRecord {
  readonly id: string;
  readonly company_id?: string | undefined;
  readonly dashboard_key: string;
  readonly label: string;
  readonly scope: string;
  readonly role_id?: string | undefined;
  readonly is_default: boolean;
}

export interface WidgetInstanceRecord {
  readonly id: string;
  readonly company_id?: string | undefined;
  readonly dashboard_definition_id?: string | undefined;
  readonly dashboard_key: string;
  readonly widget_type_key: string;
  readonly title: string;
  readonly config: Readonly<Record<string, unknown>>;
  readonly sort_order: number;
  readonly default_size?: string | undefined;
  readonly default_height?: string | undefined;
  readonly is_visible_default: boolean;
  readonly source: string;
  readonly drill_down?: Readonly<Record<string, unknown>> | undefined;
}

export function moduleCodeForSurface(dashboardKey: string): string | undefined {
  return DASHBOARD_SURFACES.find((s) => s.key === dashboardKey)?.moduleCode;
}

export function isNavigationWidgetType(widgetType: string): boolean {
  return widgetType === 'quick-links' || widgetType === 'nav-cards';
}

/** The designer, open on the `dashboardKey` surface. */
export function designerPath(dashboardKey = 'main'): string {
  const path = erpModulePath('dashboard', 'designer');
  return dashboardKey === 'main' ? path : `${path}?dashboard=${encodeURIComponent(dashboardKey)}`;
}

/** The widget builder for a surface: editing an instance, or starting from a type or a ready widget. */
export function widgetBuilderPath(
  dashboardKey: string,
  extra: { readonly instance?: string; readonly type?: string; readonly preset?: string } = {},
): string {
  let path = `${erpModulePath('dashboard', 'widget-builder')}?dashboard=${encodeURIComponent(dashboardKey)}`;
  if (extra.instance) path += `&instance=${encodeURIComponent(extra.instance)}`;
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
}): Promise<string> {
  const res = await callErpFunction<{ readonly id?: string } | null>(
    'assignDashboardToRole',
    payload,
  );
  return res?.id ?? '';
}

export async function queryRemoteWidgetData(
  payload: {
    readonly tenant_id: string;
    readonly company_id?: string | undefined;
    readonly widget_type_key: string;
    readonly config: Readonly<Record<string, unknown>>;
    readonly period?: string | undefined;
  },
  signal?: AbortSignal,
): Promise<unknown> {
  const res = await callErpFunction<{ readonly data?: unknown } | null>(
    'queryWidgetData',
    payload,
    signal,
  );
  return res?.data ?? res;
}

export interface RemoteWidgetBatchItem {
  readonly tenant_id: string;
  readonly company_id?: string | undefined;
  readonly widget_type_key: string;
  readonly config: Readonly<Record<string, unknown>>;
  readonly period?: string | undefined;
}

export interface RemoteWidgetBatchResult {
  readonly data?: unknown;
  readonly error?: string | undefined;
}

export async function resolveRemoteDashboard(
  payload: {
    readonly tenant_id: string;
    readonly company_id?: string | undefined;
    readonly dashboard_key: string;
  },
  signal?: AbortSignal,
): Promise<readonly WidgetInstanceRecord[]> {
  const res = await callErpFunction<{
    readonly instances?: readonly WidgetInstanceRecord[];
  } | null>('resolveDashboardForUser', payload, signal);
  return Array.isArray(res?.instances) ? res.instances : [];
}

export async function queryRemoteWidgetsBatch(
  payload: {
    readonly tenant_id: string;
    readonly company_id?: string | undefined;
    readonly widgets: readonly RemoteWidgetBatchItem[];
  },
  signal?: AbortSignal,
): Promise<readonly RemoteWidgetBatchResult[]> {
  const res = await callErpFunction<{
    readonly results?: readonly RemoteWidgetBatchResult[];
  } | null>('queryWidgetsData', payload, signal);
  return Array.isArray(res?.results) ? res.results : [];
}
