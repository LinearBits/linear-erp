import { erpModulePath } from '@erp/erpPaths';
import { canReadModuleSettings } from '@erp/kit/settingsPermissions';
import { RULE_GROUPS, type RuleGroup } from './storeRules';
import { POS_FEATURES } from './posSettings';
import { SELF_SERVICE_FIELDS } from './myProfile';
import { MODULE_SETTINGS, RECEIVING_SETTINGS, type ModuleSettingsSchema } from './settingsSchema';

/**
 * Every setting in the ERP, one entry each: its name, the panel it sits in,
 * the page that holds it, and what the viewer needs to see that page. The
 * settings pages' own definitions (module schemas, store rules, till
 * features) feed it, so a new setting is findable the moment it is drawn.
 * Workspace pages of other modules (security, single sign-on, webhooks) are
 * listed by URL.
 */
export interface SettingsEntry {
  readonly id: string;
  readonly label: string;
  /** The panel it sits in; equal to `label` for an entry that is a whole panel. */
  readonly section: string;
  readonly page: string;
  readonly to: string;
  readonly alternateTo?: string | undefined;
  readonly hint?: string | undefined;
  /** Other words people use for it. */
  readonly keywords?: string | undefined;
  /** Each group is "any one of these backend modules"; every group must pass. */
  readonly needs: readonly (readonly string[])[];
  readonly permission?: string | undefined;
  readonly moduleCategory?: string | undefined;
  /** The page scrolls to and focuses it from `?find=<label>`. */
  readonly focusable: boolean;
}

const S = (sub: string) => erpModulePath('settings', sub);
const A = (sub: string) => erpModulePath('access', sub);

function fromSchema(
  schema: ModuleSettingsSchema,
  page: string,
  to: string,
  permission?: string,
  needs: readonly (readonly string[])[] = [schema.backendModules],
  moduleCategory?: string,
): SettingsEntry[] {
  return schema.sections.flatMap((section) =>
    section.fields.map((field) => ({
      id: `${schema.category}.${field.key}`,
      label: field.label,
      section: section.title,
      page,
      to,
      hint: field.hint,
      keywords: `${schema.title} ${field.key.replace(/_/g, ' ')}`,
      needs,
      permission,
      moduleCategory,
      focusable: true,
    })),
  );
}

function fromRules(
  group: RuleGroup,
  page: string,
  to: string,
  permission: string,
  needs: readonly (readonly string[])[],
): SettingsEntry[] {
  return group.sections.flatMap((section) =>
    section.rules.map((rule) => ({
      id: `${group.category}.${rule.key}`,
      label: rule.label,
      section: section.title,
      page,
      to,
      hint: rule.hint,
      keywords: `${group.title} ${rule.key.replace(/_/g, ' ')}`,
      needs,
      permission,
      focusable: true,
    })),
  );
}

interface Plain {
  readonly label: string;
  readonly hint?: string;
  readonly keywords?: string;
}

function plain(
  idPrefix: string,
  page: string,
  section: string,
  to: string,
  items: readonly Plain[],
  extra: Pick<SettingsEntry, 'needs' | 'permission' | 'focusable'>,
): SettingsEntry[] {
  return items.map((item) => ({
    id: `${idPrefix}.${item.label.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`,
    label: item.label,
    section,
    page,
    to,
    hint: item.hint,
    keywords: item.keywords,
    ...extra,
  }));
}

const group = (category: RuleGroup['category']) => RULE_GROUPS.find((g) => g.category === category);

/** Builds the full index; `visibleSettings` narrows it to what the viewer can open. */
export function buildSettingsIndex(): SettingsEntry[] {
  const out: SettingsEntry[] = [];
  const free = { needs: [], focusable: true } as const;

  out.push(
    ...plain(
      'company',
      'Company profile',
      'Company',
      S('companies'),
      [
        { label: 'Company name', keywords: 'business name trading name' },
        { label: 'Legal name', keywords: 'registered name' },
        {
          label: 'Currency',
          hint: 'The currency the books are kept in.',
          keywords: 'base currency',
        },
        { label: 'Time zone', keywords: 'timezone clock' },
        { label: 'Tax ID', keywords: 'vat number tax number' },
        { label: 'Address', keywords: 'street city country postal code' },
        {
          label: 'Logo URL',
          hint: 'Shown on receipts and invoices.',
          keywords: 'logo image brand',
        },
      ],
      { needs: [], permission: 'companies:view', focusable: false },
    ),
    ...plain(
      'apps',
      'Apps',
      'Apps',
      S('apps'),
      [{ label: 'Turn apps on or off', keywords: 'modules plugins enable disable features' }],
      { needs: [], permission: 'plugins:view', focusable: false },
    ),
    ...plain(
      'own-fields',
      'Your own fields',
      'Your own fields',
      S('own-fields'),
      [
        {
          label: 'Your own fields',
          hint: 'What your forms ask that the standard ones do not.',
          keywords: 'custom fields extra columns attributes properties',
        },
      ],
      { needs: [], permission: 'customfield:manage', focusable: false },
    ),
    ...plain(
      'email',
      'Company email',
      'Your own mail server',
      S('email'),
      [
        {
          label: 'Your own mail server',
          hint: 'Send receipts, invoices and campaigns from your own address.',
          keywords: 'smtp email sender from address password port gmail outlook',
        },
        {
          label: 'Campaign mails a day',
          keywords: 'marketing newsletter limit',
        },
      ],
      { needs: [], permission: 'settings:configure', focusable: false },
    ),
    ...plain(
      'online-payments',
      'Online payments',
      'Your own Stripe or Revolut account',
      S('online-payments'),
      [
        {
          label: 'Your own Stripe or Revolut account',
          hint: 'Take payments straight into your own account.',
          keywords:
            'stripe revolut card payment provider secret key webhook signing secret checkout',
        },
        {
          label: 'Let customers pay invoices online',
          keywords: 'pay now button invoice link card online',
        },
      ],
      { needs: [], permission: 'settings:configure', focusable: false },
    ),
    ...plain(
      'texts',
      'Text messages',
      'Your own Twilio account',
      S('texts'),
      [
        {
          label: 'Your own Twilio account',
          hint: 'Text customers about bookings and online orders.',
          keywords: 'sms text message twilio account sid auth token sender phone number',
        },
        {
          label: 'Text guests about online orders',
          keywords: 'sms text online order accepted ready declined link',
        },
        {
          label: 'Texts a day',
          keywords: 'sms daily limit cap twilio bill',
        },
      ],
      { needs: [], permission: 'settings:configure', focusable: false },
    ),
    ...plain(
      'setup',
      'Getting started',
      'Set-up steps',
      S('getting-started'),
      [{ label: 'Set-up checklist', keywords: 'onboarding first steps progress' }],
      { needs: [], focusable: false },
    ),
  );

  const finance = { needs: [['finance']], permission: 'account:view', focusable: true } as const;
  out.push(
    ...plain(
      'finance',
      'Finance',
      'Default accounts',
      S('finance'),
      [
        {
          label: 'Default accounts',
          hint: 'The account each kind of posting books to.',
          keywords: 'posting profile chart of accounts gl mapping',
        },
      ],
      finance,
    ),
    ...plain(
      'finance',
      'Finance',
      'Fiscal year and currency',
      S('finance'),
      [
        { label: 'Base currency', keywords: 'home currency books' },
        { label: 'Fiscal year starts in', keywords: 'financial year month periods' },
        { label: 'Exchange rates stay valid for (days)', keywords: 'fx rate age' },
        { label: 'Prices include tax', keywords: 'tax inclusive' },
        { label: 'Other currencies on documents', keywords: 'foreign currency multi currency' },
      ],
      finance,
    ),
    ...plain(
      'finance',
      'Finance',
      'Bills, aging and budgets',
      S('finance'),
      [
        { label: 'Supplier bill terms', keywords: 'payment terms net 30 payables' },
        { label: 'Aging columns (days)', keywords: 'aging buckets receivables overdue' },
        { label: 'Budgets', keywords: 'budget control warn block' },
        { label: 'Subscription grace period (days)', keywords: 'overdue renewal' },
      ],
      finance,
    ),
  );

  const stock = group('inventory');
  if (stock)
    out.push(...fromRules(stock, 'Inventory', S('inventory'), 'inventory:view', [['inventory']]));
  const purchasing = group('purchasing');
  if (purchasing) {
    out.push(
      ...fromRules(purchasing, 'Purchasing', S('purchasing'), 'purchasing:view', [
        purchasing.backendModules,
      ]).map((entry) => ({ ...entry, alternateTo: S('inventory') })),
      ...fromSchema(RECEIVING_SETTINGS, 'Purchasing', S('purchasing'), 'purchasing:view').map(
        (entry) => ({ ...entry, alternateTo: S('inventory') }),
      ),
    );
  }

  out.push(
    ...plain(
      'pos.features',
      'Point of sale',
      'Till features',
      S('pos'),
      POS_FEATURES.map((f) => ({
        label: f.label,
        hint: f.hint,
        keywords: f.key.replace(/_/g, ' '),
      })),
      { needs: [['pos']], permission: 'pos:view', focusable: true },
    ),
  );
  const till = group('pos');
  if (till) out.push(...fromRules(till, 'Point of sale', S('pos'), 'pos:view', [['pos']]));
  out.push(
    ...plain(
      'pos.terminal',
      'Point of sale',
      'What a till loads',
      S('pos'),
      [{ label: 'What a till loads', keywords: 'register terminal configuration printer drawer' }],
      { needs: [['pos']], permission: 'pos:view', focusable: true },
    ),
  );

  for (const schema of MODULE_SETTINGS) {
    out.push(
      ...fromSchema(
        schema,
        `${schema.title} settings`,
        S(`configure/${schema.category}`),
        undefined,
        [schema.backendModules],
        schema.category,
      ),
    );
  }

  out.push(
    ...plain(
      'prefs',
      'Preferences',
      'Language and formats',
      S('preferences'),
      [
        { label: 'Language and region', keywords: 'locale language' },
        { label: 'Date style', keywords: 'date format' },
        { label: 'Currency display', keywords: 'currency symbol code' },
      ],
      free,
    ),
    ...plain(
      'prefs',
      'Preferences',
      'Screens',
      S('preferences'),
      [
        { label: 'Density', keywords: 'compact comfortable spacious spacing' },
        { label: 'Page width', keywords: 'full width centred centered layout' },
        { label: 'Page descriptions', keywords: 'lede subtitle header text' },
        { label: 'Summary tiles', keywords: 'kpi figures stats cards' },
        { label: 'Focus mode', keywords: 'hide navigation rail sidebar distraction' },
      ],
      free,
    ),
    ...plain(
      'profile',
      'My profile',
      'Contact details',
      S('profile'),
      SELF_SERVICE_FIELDS.map((f) => ({ label: f.label, keywords: 'my contact me' })),
      free,
    ),
  );

  // Workspace administration lives in People and access.
  const owner = { needs: [], permission: 'settings:configure', focusable: false } as const;
  out.push(
    ...plain(
      'security',
      'Security',
      'Two-step sign-in',
      A('security'),
      [{ label: 'Two-step sign-in', keywords: 'mfa 2fa two factor authentication' }],
      owner,
    ),
    ...plain(
      'security',
      'Security',
      'Address allow-list',
      A('security'),
      [
        { label: 'Allowed addresses', keywords: 'ip allowlist cidr network' },
        { label: 'Enforce for people', keywords: 'ip allowlist web' },
        { label: 'Enforce for API keys', keywords: 'ip allowlist api' },
      ],
      owner,
    ),
    ...plain(
      'security',
      'Security',
      'Till security',
      A('security'),
      [
        { label: 'Keep a till paired for (days)', keywords: 'pos device pairing' },
        { label: 'Till network addresses', keywords: 'pos ip cidr' },
        { label: 'Require a device fingerprint', keywords: 'pos device' },
      ],
      { needs: [['pos']], permission: 'pos:manage', focusable: false },
    ),
    ...plain(
      'privacy',
      'Privacy requests',
      'Privacy rules',
      A('privacy'),
      [
        {
          label: 'Years invoices and payslips keep the name',
          keywords: 'privacy gdpr erase delete customer personal data',
        },
        { label: 'Days to answer a request', keywords: 'privacy gdpr subject access' },
      ],
      { ...owner, permission: 'privacyrequest:configure' },
    ),
    ...plain(
      'sso',
      'Single sign-on',
      'Identity provider',
      A('sso'),
      [
        { label: 'Allow sign-in through the identity provider', keywords: 'sso oidc saml okta' },
        { label: 'Allowed email domains', keywords: 'sso domain' },
        { label: 'Client ID and secret', keywords: 'sso oidc client credentials' },
      ],
      owner,
    ),
    ...plain(
      'webhooks',
      'Webhooks',
      'Webhooks',
      A('webhooks'),
      [{ label: 'Webhooks', keywords: 'events callbacks integrations http post' }],
      owner,
    ),
    ...plain(
      'apikeys',
      'API keys',
      'API keys',
      A('api-keys'),
      [{ label: 'API keys', keywords: 'tokens integration access scopes' }],
      { needs: [], permission: 'apikey:view', focusable: false },
    ),
    ...plain(
      'billing',
      'Billing',
      'Plan and payment',
      A('billing'),
      [{ label: 'Plan and payment method', keywords: 'subscription invoices card' }],
      { needs: [], permission: 'billing:view', focusable: false },
    ),
    ...plain(
      'roles',
      'Roles',
      'Roles',
      A('roles'),
      [{ label: 'Roles and permissions', keywords: 'rbac access rights matrix' }],
      { needs: [], permission: 'roles:view', focusable: false },
    ),
    ...plain(
      'templates',
      'Document templates',
      'Templates',
      erpModulePath('templates', 'catalog'),
      [{ label: 'Invoice and order layouts', keywords: 'print template pdf quotation' }],
      { needs: [['templates']], permission: 'templates:view', focusable: false },
    ),
  );
  return out;
}

export function visibleSettings(
  entries: readonly SettingsEntry[],
  hasModule: (codes: readonly string[]) => boolean,
  can: (permission: string | undefined) => boolean,
): SettingsEntry[] {
  return entries.filter(
    (entry) =>
      entry.needs.every((codes) => hasModule(codes)) &&
      can(entry.permission) &&
      (!entry.moduleCategory || canReadModuleSettings(entry.moduleCategory, can)),
  );
}
