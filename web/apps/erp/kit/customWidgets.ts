import { erpModulePath } from '@erp/erpPaths';
import { callErpFunction } from '@erp-platform/api/client';

export const DASHBOARD_PERIODS = [
  { value: 'today', label: 'Today', days: 1, previous: 'yesterday' },
  { value: '7d', label: '7 days', days: 7, previous: 'the 7 days before' },
  { value: '30d', label: '30 days', days: 30, previous: 'the 30 days before' },
  { value: '90d', label: '90 days', days: 90, previous: 'the 90 days before' },
] as const;

export type DashboardPeriod = (typeof DASHBOARD_PERIODS)[number]['value'];

export const DEFAULT_DASHBOARD_PERIOD: DashboardPeriod = '30d';

export function isDashboardPeriod(value: unknown): value is DashboardPeriod {
  return DASHBOARD_PERIODS.some((p) => p.value === value);
}

export function dashboardPeriod(value: DashboardPeriod) {
  return DASHBOARD_PERIODS.find((p) => p.value === value) ?? DASHBOARD_PERIODS[2];
}

/** The next longer period the dashboard offers, or null after the longest. */
export function longerPeriod(value: DashboardPeriod): DashboardPeriod | null {
  const index = DASHBOARD_PERIODS.findIndex((p) => p.value === value);
  return DASHBOARD_PERIODS[index + 1]?.value ?? null;
}

export type WidgetSpan = 'full' | 'wide' | 'narrow';

export const WIDGET_SPANS: readonly { readonly value: WidgetSpan; readonly label: string }[] = [
  { value: 'narrow', label: 'S' },
  { value: 'wide', label: 'M' },
  { value: 'full', label: 'L' },
];

const SPAN_NAMES: Readonly<Record<WidgetSpan, string>> = {
  narrow: 'one column',
  wide: 'two columns',
  full: 'full width',
};

export function spanName(span: WidgetSpan): string {
  return SPAN_NAMES[span];
}

export function isWidgetSpan(value: unknown): value is WidgetSpan {
  return value === 'full' || value === 'wide' || value === 'narrow';
}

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

export interface DashboardTemplateWidgetLayout {
  readonly id: string;
  readonly widget_type_key: string;
  readonly title: string;
  readonly default_size?: string | undefined;
  readonly sort_order: number;
  readonly is_visible_default: boolean;
}

export interface DashboardTemplateLayout {
  readonly version: 1;
  readonly surface: string;
  readonly hidden?: readonly string[] | undefined;
  readonly order?: readonly string[] | undefined;
  readonly sizes?: Readonly<Record<string, WidgetSpan>> | undefined;
  readonly widgets?: readonly DashboardTemplateWidgetLayout[] | undefined;
}

export interface DashboardTemplateRecord {
  readonly id: string;
  readonly company_id?: string | undefined;
  readonly dashboard_key: string;
  readonly label: string;
  readonly scope: string;
  readonly role_id?: string | undefined;
  readonly is_default: boolean;
  readonly layout?: DashboardTemplateLayout | Readonly<Record<string, unknown>> | undefined;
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

export function isNavigationWidgetType(widgetType: string): boolean {
  return widgetType === 'quick-links' || widgetType === 'nav-cards';
}

/** The designer, open on the `dashboardKey` surface. */
export function designerPath(dashboardKey = 'main'): string {
  const path = erpModulePath('dashboard', 'designer');
  return dashboardKey === 'main' ? path : `${path}?dashboard=${encodeURIComponent(dashboardKey)}`;
}

/** Snapshots the current surface's custom widget arrangement (and optional main overview layout). */
export function buildDashboardTemplateLayout(
  surface: string,
  widgets: readonly WidgetInstanceRecord[],
  mainLayout?: {
    readonly hidden: readonly string[];
    readonly order: readonly string[];
    readonly sizes: Readonly<Record<string, WidgetSpan>>;
  },
): DashboardTemplateLayout {
  return {
    version: 1,
    surface,
    ...(mainLayout
      ? {
          hidden: [...mainLayout.hidden],
          order: [...mainLayout.order],
          sizes: { ...mainLayout.sizes },
        }
      : {}),
    widgets: widgets.map((w) => ({
      id: w.id,
      widget_type_key: w.widget_type_key,
      title: w.title,
      ...(w.default_size ? { default_size: w.default_size } : {}),
      sort_order: w.sort_order,
      is_visible_default: w.is_visible_default,
    })),
  };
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
