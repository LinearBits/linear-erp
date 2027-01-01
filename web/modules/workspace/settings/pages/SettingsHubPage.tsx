import { useMemo, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  BoxesIcon,
  Building2Icon,
  CompassIcon,
  LayoutGridIcon,
  LayoutTemplateIcon,
  LandmarkIcon,
  ListIcon,
  ListPlusIcon,
  CreditCardIcon,
  MailIcon,
  MessageSquareTextIcon,
  ListTreeIcon,
  PackageIcon,
  PuzzleIcon,
  ScrollTextIcon,
  SettingsIcon,
  SlidersHorizontalIcon,
  StoreIcon,
  Table2Icon,
  UserCircleIcon,
  WorkflowIcon,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { useErpConfiguration } from '@erp/hooks/useErpConfiguration';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { canReadModuleSettings } from '@erp/kit/settingsPermissions';
import { normalizeText } from '../lib/settingsSearch';
import { useErpCan, useErpCompany } from '@erp/hooks/useErpSession';
import { useScreenPref, useViewMode } from '@erp/hooks/useScreenPref';
import { CopyButton } from '@erp/components/CopyButton';
import { ButtonLink } from '@erp/components/ButtonLink';
import { ErpPage } from '@erp/components/ErpPage';
import { StudioQuickActions, type StudioQuickAction } from '@erp/components/StudioStatBar';
import { NoMatches } from '@erp/components/HubParts';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import {
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpSwitch,
  ErpToolbar,
  ViewToggle,
} from '@erp/components/PageKit';
import { MODULE_SETTINGS } from '../lib/settingsSchema';
import { companyProfilePath } from '../lib/common';
import { useModulesOn } from '../lib/data';
import {
  SettingsResults,
  SettingsSearchField,
  useSettingsSearch,
  useVisibleSettings,
} from '../components/SettingsFinder';
import { HubCard, type HubLayout } from './HubCard';
import {
  AppsSummary,
  CompanySummary,
  FinanceSummary,
  HubKpis,
  ModuleSummary,
  PreferencesSummary,
  ProfileSummary,
  SetupSummary,
  StockSummary,
  TillSummary,
} from './HubSummaries';

const LAYOUTS = ['cards', 'list'] as const satisfies readonly HubLayout[];
const LAYOUT_OPTIONS = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'list', label: 'List', icon: ListIcon },
] as const;
const MATCH_LIMIT = 8;

interface CardDef {
  readonly id: string;
  readonly group: 'business' | 'operations' | 'modules' | 'automation' | 'you';
  readonly to: string;
  readonly icon: LucideIcon;
  readonly title: string;
  readonly description: string;
  readonly keywords: string;
  readonly summary: ReactNode;
}

const GROUPS: readonly {
  readonly id: CardDef['group'];
  readonly hue: 'indigo' | 'emerald' | 'sky' | 'teal' | 'violet';
  readonly title: string;
  readonly hint: string;
}[] = [
  {
    id: 'business',
    hue: 'indigo',
    title: 'Your business',
    hint: 'The company, its apps and the first steps.',
  },
  {
    id: 'operations',
    hue: 'emerald',
    title: 'Money, stock and the till',
    hint: 'The rules every sale, receipt and posting follows.',
  },
  {
    id: 'modules',
    hue: 'sky',
    title: 'Module settings',
    hint: 'Terms, numbering, approvals and pay for each app.',
  },
  {
    id: 'automation',
    hue: 'teal',
    title: 'Templates and automation',
    hint: 'Printed documents, starter packs and business rules.',
  },
  { id: 'you', hue: 'violet', title: 'You', hint: 'Only you see these.' },
];

/**
 * `/erp/settings`: every settings area as a card with its current values, so
 * an owner sees how the business is set up at a glance and opens the one to
 * change. Cards follow the enabled apps and the viewer's permissions; the
 * viewer picks cards or a list, and whether current values show.
 */
export default function SettingsHubPage() {
  const can = useErpCan();
  const company = useErpCompany();
  const has = useModulesOn();
  const canAccounts = can('account:view') && has(['finance']);
  const [layout, setLayout] = useViewMode<HubLayout>(LAYOUTS, 'cards');
  const [showValues, setShowValues] = useScreenPref<boolean>('values', true);
  const { canOpen } = useErpConfiguration();
  const [area, setArea] = useQueryParam('group', '');
  const [order, setOrder] = useQueryParam('order', '');
  const entries = useVisibleSettings();
  const allPath = erpModulePath('settings', 'all');

  const cards = useMemo<CardDef[]>(() => {
    const out: CardDef[] = [
      {
        id: 'setup',
        group: 'business',
        to: erpModulePath('settings', 'getting-started'),
        icon: CompassIcon,
        title: 'Getting started',
        description: 'The first steps to get the business ready to sell.',
        keywords: 'setup onboarding checklist first steps',
        summary: <SetupSummary />,
      },
      {
        id: 'company',
        group: 'business',
        to: companyProfilePath(company?.id),
        icon: Building2Icon,
        title: 'Company profile',
        description: 'Name, address, currency, time zone and what documents print.',
        keywords: 'company address phone tax id logo currency timezone',
        summary: <CompanySummary />,
      },
    ];
    if (can('plugins:view'))
      out.push({
        id: 'apps',
        group: 'business',
        to: erpModulePath('settings', 'apps'),
        icon: PuzzleIcon,
        title: 'Apps',
        description: 'Turn the apps your business runs on or off.',
        keywords: 'modules plugins enable disable',
        summary: <AppsSummary />,
      });
    if (can('customfield:manage'))
      out.push({
        id: 'own-fields',
        group: 'business',
        to: erpModulePath('settings', 'own-fields'),
        icon: ListPlusIcon,
        title: 'Your own fields',
        description: 'Add what your customers, products, orders and other records need to say.',
        keywords: 'custom fields extra columns attributes properties',
        summary: 'Customers · Products · Orders · Bills · Employees',
      });
    if (can('settings:configure'))
      out.push({
        id: 'email',
        group: 'business',
        to: erpModulePath('settings', 'email'),
        icon: MailIcon,
        title: 'Company email',
        description: 'Send receipts, invoices and campaigns from your own address.',
        keywords: 'smtp email sender from address mail server marketing',
        summary: 'Mail server · Sender address · Campaign limit',
      });
    if (can('settings:configure'))
      out.push({
        id: 'online-payments',
        group: 'business',
        to: erpModulePath('settings', 'online-payments'),
        icon: CreditCardIcon,
        title: 'Online payments',
        description:
          'Let customers pay invoices online, straight into your own Stripe or Revolut account.',
        keywords: 'stripe revolut card pay now invoice link payment provider webhook',
        summary: 'Stripe or Revolut · Pay button on invoices',
      });
    if (can('settings:configure'))
      out.push({
        id: 'texts',
        group: 'business',
        to: erpModulePath('settings', 'texts'),
        icon: MessageSquareTextIcon,
        title: 'Text messages',
        description:
          'Text customers about bookings and online orders from your own Twilio account.',
        keywords: 'sms text message twilio phone reminder order ready stop',
        summary: 'Twilio account · Daily limit · Order texts',
      });
    if (canAccounts)
      out.push({
        id: 'finance',
        group: 'operations',
        to: erpModulePath('settings', 'finance'),
        icon: LandmarkIcon,
        title: 'Finance',
        description: 'Default accounts, fiscal year, currencies, aging and bill terms.',
        keywords: 'accounting posting accounts fiscal year currency aging bills budgets',
        summary: <FinanceSummary canAccounts={canAccounts} />,
      });
    if (can('inventory:view') && has(['inventory']))
      out.push({
        id: 'inventory',
        group: 'operations',
        to: erpModulePath('settings', 'inventory'),
        icon: BoxesIcon,
        title: 'Inventory',
        description: 'Selling below zero, counts, barcodes and receiving.',
        keywords: 'stock negative barcode counts receiving warehouse purchasing',
        summary: <StockSummary />,
      });
    if (can('pos:view') && has(['pos']))
      out.push({
        id: 'pos',
        group: 'operations',
        to: erpModulePath('settings', 'pos'),
        icon: StoreIcon,
        title: 'Point of sale',
        description: 'Payment methods, closing, discounts, voids, returns and till features.',
        keywords: 'till pos cash card returns discounts registers gift cards',
        summary: <TillSummary />,
      });
    for (const schema of MODULE_SETTINGS) {
      if (!has(schema.backendModules) || !canReadModuleSettings(schema.category, can)) continue;
      out.push({
        id: `module-${schema.category}`,
        group: 'modules',
        to: erpModulePath('settings', `configure/${schema.category}`),
        icon: SlidersHorizontalIcon,
        title: schema.title,
        description: schema.description,
        keywords: schema.sections
          .flatMap((s) => [s.title, ...s.fields.map((f) => f.label)])
          .join(' '),
        summary: <ModuleSummary schema={schema} />,
      });
    }
    if (has(['templates']) && can('templates:view')) {
      out.push({
        id: 'templates',
        group: 'automation',
        to: erpModulePath('templates', 'catalog'),
        icon: LayoutTemplateIcon,
        title: 'Document templates',
        description: 'The layouts invoices, quotations and orders print with.',
        keywords: 'templates invoice print layout partials',
        summary: 'Defaults, partials and previews',
      });
      out.push({
        id: 'letters',
        group: 'automation',
        to: erpModulePath('templates', 'letters'),
        icon: ScrollTextIcon,
        title: 'Letters',
        description: 'Certificates, offers and payment letters on your letterhead.',
        keywords: 'letter certificate offer warning salary employment template',
        summary: 'Ready letters in English and Arabic',
      });
    }
    if (has(['templates']) && can('plugins:view')) {
      out.push({
        id: 'packs',
        group: 'automation',
        to: erpModulePath('templates', 'packs'),
        icon: PackageIcon,
        title: 'Industry packs',
        description: 'The apps, receipts, rules and workflows one kind of business needs.',
        keywords:
          'industry pack retail cafe restaurant wholesale ecommerce online services grocery fashion electronics pharmacy repair office payroll starter',
        summary: 'Shop · Restaurant · Pharmacy · Repair · Office',
      });
    }
    if (has(['workflow']) && can('workflowlogic:view'))
      out.push({
        id: 'logic',
        group: 'automation',
        to: erpModulePath('workflow', 'logic'),
        icon: Table2Icon,
        title: 'Business rules',
        description:
          'What decides in every app: discounts, credit, returns, approvals, stock and pay.',
        keywords: 'logic studio rules decision tables conditions policy simulator',
        summary: 'Change a rule, try it, then publish it',
      });
    if (has(['workflow']) && can('workflows:view'))
      out.push({
        id: 'workflows',
        group: 'automation',
        to: erpModulePath('workflow'),
        icon: WorkflowIcon,
        title: 'Workflows',
        description:
          'What happens by itself when something changes, on a schedule, or when you say so.',
        keywords: 'workflow automation flows triggers approval templates',
        summary: 'Turn one on, change it, or start from a template',
      });
    out.push(
      {
        id: 'preferences',
        group: 'you',
        to: erpModulePath('settings', 'preferences'),
        icon: SettingsIcon,
        title: 'Preferences',
        description: 'Your language, date and currency formats, and screen density.',
        keywords: 'locale language date format currency density',
        summary: <PreferencesSummary />,
      },
      {
        id: 'profile',
        group: 'you',
        to: erpModulePath('settings', 'profile'),
        icon: UserCircleIcon,
        title: 'My profile',
        description: 'Your account and the contact details on your employee record.',
        keywords: 'me profile phone emergency contact photo',
        summary: <ProfileSummary />,
      },
    );
    return out.filter((card) => canOpen?.(card.to) !== false);
  }, [has, can, company?.id, canAccounts, canOpen]);

  const groups = GROUPS.filter((group) => cards.some((card) => card.group === group.id));
  const selected = groups.find((group) => group.id === area);
  const scoped = selected ? cards.filter((card) => card.group === selected.id) : cards;
  const search = useSettingsSearch(
    selected ? entries.filter((entry) => scoped.some((card) => card.to === entry.to)) : entries,
    MATCH_LIMIT,
  );
  const { query, finder } = search;
  const q = query.trim();
  const terms = normalizeText(q).split(' ').filter(Boolean);
  const matching = terms.length
    ? scoped.filter((card) => {
        const label = normalizeText([card.title, card.description, card.keywords].join(' '));
        return terms.every((term) => label.includes(term));
      })
    : scoped;
  const shown =
    order === 'name' ? [...matching].sort((a, b) => a.title.localeCompare(b.title)) : matching;
  const link = new URL(erpModulePath('settings'), window.location.origin);
  if (selected) link.searchParams.set('group', selected.id);
  if (order === 'name') link.searchParams.set('order', order);
  if (q) link.searchParams.set('q', q);

  return (
    <ErpPage
      size="large"
      icon={SettingsIcon}
      eyebrow="Settings"
      title="General settings"
      description="Manage your workspace, company defaults, and personal preferences."
      actions={
        <>
          {canOpen?.(erpModulePath('settings', 'app')) !== false && (
            <ButtonLink
              to={erpModulePath('settings', 'app')}
              variant="quiet"
              icon={<SlidersHorizontalIcon className="size-3.5" />}
            >
              App configuration
            </ButtonLink>
          )}
          {canOpen?.(allPath) !== false && (
            <ButtonLink to={allPath} variant="quiet" icon={<ListTreeIcon className="size-3.5" />}>
              All settings
            </ButtonLink>
          )}
        </>
      }
    >
      <ErpStack>
        {company?.id && (
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-border-default bg-surface-75 px-3 py-1.5">
            <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-[12px] text-ink3">
              <span className="inline-flex items-center gap-1">
                Company ID
                <CopyButton value={company.id} label="Copy company ID" />
              </span>
              {company.currency && (
                <span>
                  Currency <span className="text-ink2">{company.currency}</span>
                </span>
              )}
              {company.timezone && (
                <span>
                  Time zone <span className="text-ink2">{company.timezone}</span>
                </span>
              )}
            </div>
            <StudioQuickActions
              label="Workspace admin shortcuts"
              actions={
                [
                  ...(can('pos:manage') && canOpen?.(erpModulePath('pos', 'devices')) !== false
                    ? [
                        {
                          id: 'devices',
                          label: 'POS devices',
                          icon: StoreIcon,
                          to: erpModulePath('pos', 'devices'),
                        },
                      ]
                    : []),
                  ...(can('users:view') && canOpen?.(erpModulePath('access', 'people')) !== false
                    ? [
                        {
                          id: 'access',
                          label: 'People & access',
                          icon: Building2Icon,
                          to: erpModulePath('access', 'people'),
                        },
                      ]
                    : []),
                ] satisfies StudioQuickAction[]
              }
            />
          </div>
        )}
        <ErpToolbar
          label="Find and arrange settings"
          sticky
          start={
            <SettingsSearchField
              search={search}
              label="Search settings"
              placeholder="Search settings…"
              className="max-w-md"
            />
          }
          end={
            <div className="grid w-full grid-cols-2 items-center gap-2 sm:flex sm:w-auto sm:flex-wrap">
              <select
                aria-label="Settings area"
                className={cn(INPUT_CLS, 'erp-select w-full max-w-full sm:w-auto sm:shrink-0')}
                value={selected?.id ?? ''}
                onChange={(event) => {
                  finder.setActive(0);
                  setArea(event.target.value || null);
                }}
              >
                <option value="">All areas</option>
                {groups.map((group) => (
                  <option key={group.id} value={group.id}>
                    {group.title}
                  </option>
                ))}
              </select>
              <select
                aria-label="Card order"
                className={cn(INPUT_CLS, 'erp-select w-full sm:w-auto sm:shrink-0')}
                value={order === 'name' ? order : ''}
                onChange={(event) => setOrder(event.target.value || null)}
              >
                <option value="">Default order</option>
                <option value="name">A–Z</option>
              </select>
              <div className="col-span-2 flex items-center justify-between gap-2 sm:col-span-1 sm:justify-start">
                <div className="flex items-center gap-2">
                  <CopyButton value={link.href} label="Copy settings link" />
                  <ErpSwitch label="Current values" checked={showValues} onChange={setShowValues} />
                </div>
                <ViewToggle
                  label="Layout"
                  options={LAYOUT_OPTIONS}
                  value={layout}
                  onChange={setLayout}
                />
              </div>
            </div>
          }
        />
        {!q && !selected && (
          <PanelBoundary what="the settings summary">
            <HubKpis canAccounts={canAccounts} canApps={can('plugins:view')} />
          </PanelBoundary>
        )}
        {q && finder.results.length > 0 && (
          <ErpSection
            id="matches"
            title="Settings"
            count={finder.results.length}
            collapsible={false}
            landmark
            padded
            resetKeys={[q]}
          >
            <SettingsResults
              finder={finder}
              query={query}
              limit={MATCH_LIMIT}
              footer={
                <p className={cn(chromeText.xs, 'text-ink3')}>
                  {'↑ ↓ to choose, Enter to open. '}
                  {!selected &&
                    canOpen?.(allPath) !== false &&
                    finder.results.length > MATCH_LIMIT && (
                      <Link
                        className="text-[var(--eh-ink)] underline"
                        to={`${allPath}?q=${encodeURIComponent(query)}`}
                      >
                        {`See all ${formatCount(finder.results.length)}`}
                      </Link>
                    )}
                </p>
              }
            />
          </ErpSection>
        )}
        {shown.length === 0 && (!q || finder.results.length === 0) ? (
          <NoMatches
            title={`No settings match “${q}”`}
            hint="Try another word, like currency, till or payroll."
            onClear={search.clear}
            clearLabel="Clear search"
          />
        ) : (
          groups.map((group) => {
            const inGroup = shown.filter((c) => c.group === group.id);
            if (inGroup.length === 0) return null;
            const items = inGroup.map((card) => (
              <HubCard
                key={card.id}
                layout={layout}
                to={card.to}
                icon={card.icon}
                title={card.title}
                description={card.description}
                summary={showValues ? card.summary : undefined}
              />
            ));
            return (
              <ErpSection
                key={group.id}
                id={`settings-${group.id}`}
                hue={group.hue}
                title={group.title}
                description={group.hint}
                count={inGroup.length}
                collapsible={!q}
                landmark
                padded={layout === 'cards'}
                resetKeys={[q, showValues]}
              >
                {layout === 'cards' ? (
                  <ErpGrid as="ul" min="18rem" label={group.title}>
                    {items}
                  </ErpGrid>
                ) : (
                  <ul aria-label={group.title} className="m-0 list-none divide-y divide-edge p-0">
                    {items}
                  </ul>
                )}
              </ErpSection>
            );
          })
        )}
      </ErpStack>
    </ErpPage>
  );
}
