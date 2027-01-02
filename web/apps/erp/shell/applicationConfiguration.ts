import { areBackendCodesEnabled, moduleBackendCodes, type ModulePage } from '@linearbits/sdk';
import { erpModulePath } from '@erp/erpPaths';
import type {
  AppPresentation,
  ConfigurationApp,
  ConfigurationLink,
  ErpConfiguration,
} from '@erp/hooks/useErpConfiguration';
import { canReadModuleSettings, moduleSettingsBackendModules } from '@erp/kit/settingsPermissions';
import type { ErpModuleInfo, ErpModuleMenu } from '@erp/kit/moduleMenu';
import { isModuleInProductMode } from '@/lib/navigation/productMode';
import { resolveModuleScreenHref, savedScreenAvailable } from './screens';

type Viewer = {
  readonly enabled: ReadonlySet<string> | undefined;
  readonly can: (permission: string | undefined) => boolean;
  readonly canViewModule: (module: ErpModuleMenu) => boolean;
  readonly canViewPage: (module: ErpModuleMenu, page: ModulePage) => boolean;
};

type SettingsRoute = readonly [path: string, title: string, find?: string];

const COMPANY_SETTINGS: Readonly<Record<string, SettingsRoute>> = {
  dashboard: ['configure/reports', 'Reporting defaults'],
  finance: ['finance', 'Accounting defaults'],
  giftcards: ['configure/sales', 'Gift card validity', 'Gift cards expire after'],
  inventory: ['inventory', 'Stock and receiving rules'],
  purchasing: ['purchasing', 'Purchasing rules'],
  pos: ['pos', 'Point of sale rules'],
  sales: ['configure/sales', 'Sales defaults'],
  hr: ['configure/hr', 'Company HR policies'],
  payroll: ['configure/payroll', 'Payroll defaults'],
  reports: ['configure/reports', 'Reporting defaults'],
  returns: ['pos', 'Return and refund policy', 'Return window (days)'],
  tax: ['configure/tax', 'Tax defaults'],
  workflow: ['configure/workflow', 'Workflow defaults'],
};

const CONFIGURATION_RECORDS: Readonly<Record<string, readonly string[]>> = {
  access: [
    'roles',
    'assignments',
    'role-templates',
    'security',
    'sso',
    'billing',
    'api-keys',
    'webhooks',
    'integrations',
  ],
  assets: ['categories'],
  b2b: ['tiers', 'contracts'],
  benefits: ['plans'],
  bookings: ['services'],
  budgeting: ['forecast-models'],
  catalog: [
    'categories',
    'brands',
    'units',
    'attributes',
    'attribute-values',
    'attribute-templates',
    'packages',
  ],
  collaboration: ['task-templates'],
  commissions: ['rules'],
  dashboard: ['designer', 'widget-builder'],
  events: ['ticket-types'],
  finance: [
    'accounts',
    'fiscal-periods',
    'cost-centers',
    'currencies',
    'currency-catalog',
    'exchange-rates',
  ],
  hr: ['departments', 'leave-types', 'holidays'],
  inventory: ['warehouses'],
  loyalty: ['programs', 'rewards'],
  memberships: ['tiers'],
  payroll: ['salary-components', 'salary-assignments', 'tax-brackets'],
  pos: [
    'registers',
    'staff',
    'devices',
    'cash-reasons',
    'receipt-templates',
    'terminal-configs',
    'modifier-groups',
    'modifier-options',
  ],
  'price-tags': ['templates'],
  promotions: ['rules'],
  purchasing: ['suppliers', 'contracts'],
  reservations: ['tables'],
  sales: ['price-lists', 'coupons', 'customer-groups', 'customer-segments'],
  subscriptions: ['plans'],
  tax: ['rates', 'zones'],
  templates: ['catalog', 'standard', 'partials', 'packs'],
  training: ['courses'],
  workflow: ['logic', 'approval-chains', 'workflow-templates', 'tenant-workflow-templates'],
};

const backendCodes = (module: ErpModuleInfo) => moduleBackendCodes(module);

/** Whether the person may see rules or workflows, and the app keeps records they can act on. */
function hasAutomation(module: ErpModuleMenu, viewer: Viewer): boolean {
  return (
    module.category !== 'Automation' &&
    Boolean(module.entities?.length) &&
    areBackendCodesEnabled(['workflow'], viewer.enabled) &&
    (viewer.can('workflowlogic:view') || viewer.can('workflows:view'))
  );
}

function available(module: ErpModuleMenu, path: string, viewer: Viewer): boolean {
  return savedScreenAvailable(
    module,
    erpModulePath(module.id, path),
    viewer.can,
    viewer.enabled,
    viewer.canViewPage,
  );
}

function canOpenModuleSettings(category: string, viewer: Viewer): boolean {
  const backendModules = moduleSettingsBackendModules(category);
  return Boolean(
    backendModules &&
    areBackendCodesEnabled(backendModules, viewer.enabled) &&
    canReadModuleSettings(category, viewer.can),
  );
}

function recordLink(
  module: ErpModuleMenu,
  path: string,
  viewer: Viewer,
): ConfigurationLink | undefined {
  if (!available(module, path, viewer)) return undefined;
  const page = module.pages?.find((item) => item.path === path);
  if (page) return { href: resolveModuleScreenHref(module, page), title: page.title };
  const surface = module.entities?.find((item) => item.id === path);
  if (!surface) return undefined;
  return {
    href: erpModulePath(module.id, path),
    title: surface.title,
    description: surface.description,
  };
}

export function applicationConfiguration(
  modules: readonly ErpModuleMenu[],
  viewer: Viewer,
): ErpConfiguration {
  const byId = new Map(modules.map((module) => [module.id, module]));
  const settingsModule = byId.get('settings');
  if (!settingsModule || !viewer.canViewModule(settingsModule)) {
    return { apps: [], appPath: () => undefined, canOpen: () => false };
  }

  const appPaths = new Map<string, string>();
  const aliases = new Map<string, string>();
  const presentations = new Map<string, AppPresentation>();
  const apps: ConfigurationApp[] = [];
  const enabled = viewer.enabled;
  for (const module of modules) {
    if (!isModuleInProductMode(module, 'erp')) continue;
    const codes = backendCodes(module);
    // Disabled apps still need catalogue artwork, but never receive a configuration link here.
    const presentation = { id: module.id, category: module.category, icon: module.icon };
    presentations.set(module.id, presentation);
    for (const code of codes) {
      if (!presentations.has(code)) presentations.set(code, presentation);
    }
    if (
      module === settingsModule ||
      !viewer.canViewModule(module) ||
      (enabled?.size && codes.length && !codes.some((code) => enabled.has(code)))
    ) {
      continue;
    }

    const settings: ConfigurationLink[] = [];
    const route = COMPANY_SETTINGS[module.id];
    if (route) {
      const [path, title, find] = route;
      const category = path.startsWith('configure/') ? path.slice('configure/'.length) : undefined;
      if (
        available(settingsModule, path, viewer) &&
        (!category || canOpenModuleSettings(category, viewer))
      ) {
        const href = erpModulePath('settings', path);
        settings.push({
          href: find ? `${href}?${new URLSearchParams({ find })}` : href,
          title,
        });
      }
    }
    for (const page of module.pages ?? []) {
      if (
        (page.path === 'settings' ||
          page.path === 'configuration' ||
          page.path === 'notification-preferences') &&
        available(module, page.path, viewer)
      ) {
        settings.push({ href: resolveModuleScreenHref(module, page), title: page.title });
      }
    }
    const records = (CONFIGURATION_RECORDS[module.id] ?? []).flatMap((path) => {
      const link = recordLink(module, path, viewer);
      return link ? [link] : [];
    });
    if (!settings.length && !records.length && !hasAutomation(module, viewer)) continue;

    const href = erpModulePath('settings', `app/${module.id}`);
    apps.push({
      id: module.id,
      title: module.title,
      category: module.category,
      icon: module.icon,
      href,
      settings,
      records,
    });
    appPaths.set(module.id, href);
    for (const code of codes) {
      if (!aliases.has(code)) aliases.set(code, href);
    }
  }
  return {
    apps,
    appPresentation: (id) => presentations.get(id),
    appPath: (id) => appPaths.get(id) ?? aliases.get(id),
    canOpen: (href) => {
      const pathname = href.split(/[?#]/, 1)[0] ?? '';
      const parts = pathname.split('/');
      const id = parts[1] === 'erp' ? parts[2] : undefined;
      const module = id ? byId.get(id) : undefined;
      const category = id === 'settings' && parts[3] === 'configure' ? parts[4] : undefined;
      return Boolean(
        module &&
        viewer.canViewModule(module) &&
        areBackendCodesEnabled(backendCodes(module), enabled) &&
        (!category || canOpenModuleSettings(category, viewer)) &&
        savedScreenAvailable(module, pathname, viewer.can, enabled, viewer.canViewPage),
      );
    },
  };
}
