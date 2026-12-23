const MODULE_SETTINGS_READ: Readonly<Record<string, readonly string[]>> = {
  pos: ['pos:view', 'pos:access'],
  inventory: ['inventory:view', 'product:view', 'pos:access'],
  finance: ['accounting:view', 'journals:view'],
  accounting: ['accounting:view', 'journals:view'],
  sales: ['sales:view', 'customers:view', 'invoice:create'],
  hr: ['employees:view'],
  payroll: ['payroll:view'],
  tax: ['tax:view', 'taxrule:view'],
  collections: ['invoice:view', 'accounting:view'],
  purchasing: ['purchasing:view'],
  reports: ['reports:view', 'dashboard:view'],
  workflow: ['workflows:view'],
  bookings: ['appointment:view', 'reservation:view'],
  memberships: ['member:view'],
};

export const MODULE_SETTINGS_BACKEND_MODULES = {
  sales: ['sales'],
  tax: ['tax', 'finance'],
  collections: ['finance'],
  purchasing: ['purchasing', 'receiving'],
  hr: ['hr'],
  payroll: ['payroll'],
  reports: ['reports', 'dashboard'],
  workflow: ['workflow'],
  bookings: ['bookings', 'reservations'],
  memberships: ['memberships'],
} as const;

export function moduleSettingsBackendModules(category: string): readonly string[] | undefined {
  return Object.hasOwn(MODULE_SETTINGS_BACKEND_MODULES, category)
    ? MODULE_SETTINGS_BACKEND_MODULES[category as keyof typeof MODULE_SETTINGS_BACKEND_MODULES]
    : undefined;
}

// Mirrors the getModuleSettings authorization in system/service/module_settings.go.
export function canReadModuleSettings(category: string, can: (permission: string) => boolean) {
  return (
    can('settings:view') ||
    (Object.hasOwn(MODULE_SETTINGS_READ, category) &&
      (MODULE_SETTINGS_READ[category]?.some(can) ?? false))
  );
}
