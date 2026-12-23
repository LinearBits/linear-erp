import {
  BoxesIcon,
  CompassIcon,
  LandmarkIcon,
  ListTreeIcon,
  PuzzleIcon,
  SettingsIcon,
  Settings2Icon,
  ShieldCheckIcon,
  ShoppingCartIcon,
  SlidersHorizontalIcon,
  StoreIcon,
  UserCircleIcon,
} from 'lucide-react';
import { defineEntitySurface, type ErpRecord } from '@erp/kit/entity';
import {
  COMMON_TIMEZONE_OPTIONS,
  COUNTRY_OPTIONS,
  FISCAL_MONTH_OPTIONS,
  ISO_CURRENCY_OPTIONS,
} from '@erp/kit/formDefaults';
import { updateEntity } from '@erp-platform/api/client';
import { defineModule } from '@linearbits/sdk';

/**
 * Settings (linear-erp `domains/settings`): the hub of every settings area
 * with its current values, the getting-started checklist, which apps the
 * company runs, each company's profile, finance (default accounts, fiscal
 * defaults), inventory and till rules, every module's typed settings, and
 * the viewer's own preferences and employee profile. Settings are core, so
 * the module is always listed. Sign-in and security belong to the
 * LinearBits account.
 */
export default defineModule({
  id: 'settings',
  suite: 'kernel',
  title: 'Settings',
  description: 'How the business is set up: apps, company, finance, stock, till and module rules.',
  icon: SettingsIcon,
  category: 'Workspace',
  order: 20,
  backendModules: [],
  pages: [
    {
      path: '',
      title: 'General settings',
      icon: SettingsIcon,
      load: () => import('./pages/SettingsHubPage'),
    },
    {
      path: 'all',
      title: 'All settings',
      icon: ListTreeIcon,
      load: () => import('./pages/SettingsIndexPage'),
    },
    {
      path: 'getting-started',
      title: 'Getting started',
      icon: CompassIcon,
      load: () => import('./pages/GettingStartedPage'),
    },
    {
      path: 'apps',
      title: 'Apps',
      permission: 'plugins:view',
      icon: PuzzleIcon,
      load: () => import('./pages/AppsPage'),
    },
    {
      path: 'finance',
      title: 'Finance',
      permission: 'account:view',
      icon: LandmarkIcon,
      backendModules: ['finance'],
      load: () => import('./pages/FinanceSettingsPage'),
    },
    {
      path: 'inventory',
      title: 'Inventory',
      permission: 'inventory:view',
      icon: BoxesIcon,
      backendModules: ['inventory'],
      load: () => import('./pages/InventorySettingsPage'),
    },
    {
      path: 'pos',
      title: 'Point of sale',
      permission: 'pos:view',
      icon: StoreIcon,
      backendModules: ['pos'],
      load: () => import('./pages/PosSettingsPage'),
    },
    {
      path: 'purchasing',
      title: 'Purchasing',
      permission: 'purchasing:view',
      icon: ShoppingCartIcon,
      backendModules: ['purchasing', 'receiving'],
      load: () => import('./pages/PurchasingSettingsPage'),
    },
    {
      path: 'app',
      title: 'App configuration',
      icon: SlidersHorizontalIcon,
      load: () => import('./pages/AppConfigurationPage'),
    },
    {
      path: 'app/:appId',
      title: 'App configuration',
      nav: false,
      load: () => import('./pages/AppConfigurationPage'),
    },
    {
      path: 'configure',
      title: 'Module settings',
      icon: SlidersHorizontalIcon,
      load: () => import('./pages/ModuleConfigPage'),
    },
    {
      path: 'configure/:moduleCode',
      title: 'Module settings',
      nav: false,
      load: () => import('./pages/ModuleConfigPage'),
    },
    {
      path: 'preferences',
      title: 'Preferences',
      icon: Settings2Icon,
      load: () => import('./pages/PreferencesPage'),
    },
    {
      path: 'profile',
      title: 'My profile',
      icon: UserCircleIcon,
      load: () => import('./pages/MyProfilePage'),
    },
    {
      path: 'security-billing',
      title: 'Security & billing',
      permission: 'settings:configure',
      // People and access → Security, Single sign-on and Billing cover this in full.
      nav: false,
      icon: ShieldCheckIcon,
      load: () => import('./pages/SecurityBillingPage'),
    },
  ],
  entities: [
    defineEntitySurface({
      id: 'companies',
      entity: 'Company',
      title: 'Companies',
      noun: 'Company',
      description: 'Each company’s profile, the currency its books are kept in, and its time zone.',
      resource: 'companies',
      titleField: 'name',
      defaultSort: 'name',
      searchFields: ['name', 'legal_name'],
      // The server lets only the workspace owner and tenant admins add,
      // archive or reopen a company, and refuses to archive one with an open
      // till or the last one still open.
      allowCreate: true,
      allowEdit: true,
      invalidates: ['bootstrap', 'settings:company'],
      actions: [
        {
          id: 'archive',
          label: 'Archive company',
          danger: true,
          confirm:
            'Nobody can sign in to, sell in or post to an archived company until it is reopened. Its records stay.',
          when: (record, ctx) => record['is_active'] !== false && ownsWorkspace(ctx.roles),
          whenFields: ['is_active'],
          unavailableReason: 'Only the workspace owner can archive a company.',
          run: (record: ErpRecord) =>
            updateEntity('Company', String(record['id']), { is_active: false }),
          done: 'Company archived.',
        },
        {
          id: 'reopen',
          label: 'Reopen company',
          when: (record, ctx) => record['is_active'] === false && ownsWorkspace(ctx.roles),
          whenFields: ['is_active'],
          unavailableReason: 'Only the workspace owner can reopen a company.',
          run: (record: ErpRecord) =>
            updateEntity('Company', String(record['id']), { is_active: true }),
          done: 'Company reopened.',
        },
      ],
      fields: [
        { key: 'name', label: 'Name', type: 'text', required: true, column: true },
        { key: 'legal_name', label: 'Legal name', type: 'text', column: true },
        {
          key: 'currency',
          label: 'Currency',
          type: 'text',
          required: true,
          column: true,
          defaultFrom: 'companyCurrency',
          suggestions: ISO_CURRENCY_OPTIONS,
          placeholder: 'EGP',
          hint: 'The currency the books are kept in (ISO code). Change it only before anything is posted.',
        },
        {
          key: 'timezone',
          label: 'Time zone',
          type: 'text',
          column: true,
          defaultFrom: 'companyTimezone',
          suggestions: COMMON_TIMEZONE_OPTIONS,
          placeholder: 'Africa/Cairo',
        },
        { key: 'tax_id', label: 'Tax ID', type: 'text', column: true },
        { key: 'city', label: 'City', type: 'text', column: true },
        {
          key: 'is_active',
          label: 'Active',
          type: 'boolean',
          column: true,
          readOnly: true,
        },
        { key: 'registration_number', label: 'Registration number', type: 'text', column: false },
        { key: 'email', label: 'Email', type: 'email', column: false },
        { key: 'phone', label: 'Phone', type: 'phone', column: false },
        { key: 'website', label: 'Website', type: 'url', column: false },
        { key: 'address', label: 'Address', type: 'longtext', column: false },
        { key: 'state', label: 'State or region', type: 'text', column: false },
        { key: 'postal_code', label: 'Postal code', type: 'text', column: false },
        {
          key: 'country',
          label: 'Country',
          type: 'text',
          column: false,
          suggestions: COUNTRY_OPTIONS,
        },
        {
          key: 'logo_url',
          label: 'Logo URL',
          type: 'url',
          column: false,
          hint: 'Shown on receipts and invoices.',
        },
        {
          key: 'fiscal_year_start',
          label: 'Fiscal year starts in month',
          type: 'integer',
          column: false,
          defaultValue: 1,
          options: FISCAL_MONTH_OPTIONS,
          hint: '1 for January, 12 for December. New fiscal periods follow it.',
        },
        {
          key: 'prices_include_tax',
          label: 'Prices include tax',
          type: 'boolean',
          column: false,
        },
        {
          key: 'fx_rate_max_age_days',
          label: 'Exchange rates stay valid for (days)',
          type: 'integer',
          column: false,
          defaultValue: 30,
          hint: 'A foreign-currency document needs a rate at most this old.',
        },
        { key: 'created_at', label: 'Created', type: 'datetime', column: false, readOnly: true },
      ],
    }),
    defineEntitySurface({
      id: 'company-settings',
      entity: 'CompanySettings',
      title: 'Company config keys',
      noun: 'Company setting',
      description: 'Raw configuration key/value entries persisted for the active company.',
      resource: 'settings',
      titleField: 'key',
      defaultSort: 'created_at',
      searchFields: ['key'],
      allowCreate: false,
      allowEdit: false,
      allowDelete: false,
      fields: [
        { key: 'key', label: 'Key', type: 'text', column: true },
        { key: 'updated_at', label: 'Updated', type: 'datetime', column: true },
      ],
    }),
    defineEntitySurface({
      id: 'user-preferences',
      entity: 'UserPreference',
      title: 'User preferences',
      noun: 'Preference',
      description: 'Per-user layout, notification, POS, and table column preference snapshots.',
      resource: 'settings',
      titleField: 'user_id',
      defaultSort: '-updated_at',
      allowCreate: false,
      allowEdit: false,
      allowDelete: false,
      fields: [
        { key: 'user_id', label: 'User', type: 'ref', refEntity: 'User', column: true },
        { key: 'updated_at', label: 'Updated', type: 'datetime', column: true },
      ],
    }),
  ],
});

/** Roles the server lets add, archive and reopen companies (`IsTenantAdminRole`). */
const WORKSPACE_OWNER_ROLES = new Set(['owner', 'admin', 'tenant_admin', 'platform_admin']);

function ownsWorkspace(roles: readonly string[] | undefined): boolean {
  return (roles ?? []).some((role) => WORKSPACE_OWNER_ROLES.has(role.trim().toLowerCase()));
}
