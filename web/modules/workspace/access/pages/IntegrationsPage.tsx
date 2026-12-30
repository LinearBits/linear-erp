import { useMemo, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import {
  ArrowRightIcon,
  BotIcon,
  FileUpIcon,
  KeyRoundIcon,
  LayoutGridIcon,
  ListIcon,
  MailIcon,
  MessageSquareTextIcon,
  PlugIcon,
  PuzzleIcon,
  ShieldCheckIcon,
  WebhookIcon,
  WorkflowIcon,
  type LucideIcon,
} from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, RADIUS_CTRL, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, showingOf } from '@erp/kit/format';
import { matchTerms } from '@erp/kit/termSearch';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpCompanyId } from '@erp/hooks/useErpSession';
import { CopyButton } from '@erp/components/CopyButton';
import { useQueryParam, useQueryText } from '@erp/hooks/useQueryParam';
import { useViewMode } from '@erp/hooks/useScreenPref';
import { ErpPage } from '@erp/components/ErpPage';
import {
  ErpColumns,
  ErpGrid,
  ErpSection,
  ErpStack,
  ErpToolbar,
  ViewToggle,
} from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { HubLink, KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { isKeyExpired, listApiKeys } from '../lib/api';
import { getDeliveryStatus, getSsoConfig } from '../lib/workspace';

interface Tool {
  readonly key: string;
  readonly category: 'automation' | 'data' | 'access';
  readonly to: string;
  readonly icon: LucideIcon;
  readonly title: string;
  readonly hint: string;
  readonly permission: string;
  readonly module?: string | undefined;
}

const TOOLS: readonly Tool[] = [
  {
    key: 'api-keys',
    category: 'access',
    to: erpModulePath('access', 'api-keys'),
    icon: KeyRoundIcon,
    title: 'API keys',
    hint: 'Let your own systems read and write workspace data',
    permission: 'apikey:view',
  },
  {
    key: 'webhooks',
    category: 'automation',
    to: erpModulePath('access', 'webhooks'),
    icon: WebhookIcon,
    title: 'Webhooks',
    hint: 'Send sales, stock and other events to another service',
    permission: 'settings:configure',
  },
  {
    key: 'workflows',
    category: 'automation',
    to: erpModulePath('workflow'),
    icon: WorkflowIcon,
    title: 'Workflows',
    hint: 'Automate approvals, notifications and follow-ups',
    permission: 'workflows:view',
    module: 'workflow',
  },
  {
    key: 'imports',
    category: 'data',
    to: erpModulePath('operations', 'imports'),
    icon: FileUpIcon,
    title: 'Imports',
    hint: 'Bring in customers, products and stock from files',
    permission: 'importhistory:view',
  },
  {
    key: 'apps',
    category: 'data',
    to: erpModulePath('settings', 'apps'),
    icon: PuzzleIcon,
    title: 'Apps',
    hint: 'Turn workspace apps on or off',
    permission: 'plugins:view',
  },
  {
    key: 'sso',
    category: 'access',
    to: erpModulePath('access', 'sso'),
    icon: ShieldCheckIcon,
    title: 'Single sign-on',
    hint: 'Sign in through your identity provider',
    permission: 'settings:configure',
  },
];

const TOOL_VIEWS = ['cards', 'list'] as const;
const VIEW_OPTIONS = [
  { value: 'cards', label: 'Cards', icon: LayoutGridIcon },
  { value: 'list', label: 'List', icon: ListIcon },
] as const;

function ToolRow({ tool, meta }: { readonly tool: Tool; readonly meta?: string | undefined }) {
  return (
    <li>
      <Link
        to={tool.to}
        className="flex min-h-11 items-center gap-2.5 px-3 py-2 hover:bg-panel2 focus-visible:bg-panel2"
      >
        <tool.icon className="size-4 shrink-0 text-ink3" aria-hidden />
        <span className="min-w-0 flex-1 wrap-anywhere">
          <span className={cn(chromeText.sm, 'block font-medium text-ink')}>{tool.title}</span>
          <span className={cn(chromeText.xs, 'block text-ink3')}>{tool.hint}</span>
        </span>
        {meta && <span className={cn(chromeText.sm, 'text-ink2 tabular-nums')}>{meta}</span>}
        <ArrowRightIcon aria-hidden className="size-3.5 shrink-0 text-ink3 rtl:-scale-x-100" />
      </Link>
    </li>
  );
}

function ServiceRow({
  icon: Icon,
  name,
  ready,
  message,
  link,
}: {
  readonly icon: LucideIcon;
  readonly name: string;
  readonly ready: boolean;
  readonly message: ReactNode;
  /** Where it is set up. */
  readonly link?: { readonly to: string; readonly label: string };
}) {
  return (
    <li className="flex min-w-0 items-start gap-2.5 py-[var(--erp-gap,0.5rem)] first:pt-0 last:pb-0">
      <span
        aria-hidden="true"
        className={cn(
          RADIUS_CTRL,
          'grid size-8 shrink-0 place-items-center',
          ready ? 'bg-goodbg text-good' : 'bg-[var(--eh-soft)] text-[var(--eh-ink)]',
        )}
      >
        <Icon className="size-4" />
      </span>
      <span className="min-w-0 flex-1">
        <span className={cn(chromeText.sm, 'block font-medium text-ink')}>{name}</span>
        <span className={cn(chromeText.xs, 'block text-ink3')}>{message}</span>
        {link && (
          <Link to={link.to} className={cn(chromeText.xs, 'text-accent underline')}>
            {link.label}
          </Link>
        )}
      </span>
      <Chip tone={ready ? 'good' : 'warn'} icon={null} className="shrink-0">
        {ready ? 'Ready' : 'Not set up'}
      </Chip>
    </li>
  );
}

/** The Twilio account the company texts its customers through (`getCompanyText`). */
interface TextAccount {
  readonly account: { readonly sender: string; readonly problem: string } | null;
}

/** What the text message row says: customers are texted through the company's own account only. */
function textStatus(texts: TextAccount | undefined, failed: boolean) {
  const account = texts?.account;
  if (failed || !texts)
    return {
      ready: false,
      message: failed
        ? 'Could not read the text message account. Try again.'
        : 'Checking the text message account…',
    };
  if (!account)
    return {
      ready: false,
      message:
        'No customer is texted yet. Add the company’s own Twilio account to text customers about bookings and online orders.',
    };
  if (account.problem)
    return {
      ready: false,
      message: `The Twilio account is set up, but the last text was not sent: ${account.problem}`,
    };
  return {
    ready: true,
    message: `Customers are texted from ${account.sender} through the company’s own Twilio account, for the messages turned on in Settings.`,
  };
}

/**
 * `/erp/access/integrations` (linear-erp `CompanyHubIntegrations`): the
 * platform services the workspace can use (email, text messages, single
 * sign-on, AI) and the tools that connect it to other systems. The tool
 * search lives in the URL (`?q=`).
 */
export default function IntegrationsPage() {
  const can = useErpCan();
  const bootstrap = useErpBootstrap();
  const companyId = useErpCompanyId();
  const enabled = bootstrap.data?.enabledModules;
  const [search, setSearch] = useQueryText('q');
  const [group, setGroup] = useQueryParam('category', '', {
    allowed: ['automation', 'data', 'access'],
  });
  const [order, setOrder] = useQueryParam('sort', '', { allowed: ['name'] });
  const [view, setView] = useViewMode(TOOL_VIEWS, 'cards');

  const delivery = useErpResource('access:delivery-status', getDeliveryStatus);
  const keysOn = Boolean(companyId) && can('apikey:view');
  const hooksOn = can('settings:configure');
  const keys = useErpResource(keysOn ? 'access:api-keys' : null, (signal) =>
    listApiKeys(companyId ?? '', signal),
  );
  const hooks = useErpResource(hooksOn ? 'access:webhooks:count' : null, (signal) =>
    callErpFunction<{ readonly total?: number; readonly items?: unknown[] } | null>(
      'listWebhooks',
      { page: 1, size: 1 },
      signal,
    ),
  );
  const sso = useErpResource(hooksOn ? 'access:sso' : null, getSsoConfig);
  const texts = useErpResource(hooksOn ? 'access:company-text' : null, (signal) =>
    callErpFunction<TextAccount>('getCompanyText', {}, signal),
  );

  const matches = matchTerms(search);
  const available = useMemo(
    () =>
      TOOLS.filter(
        (t) =>
          can(t.permission) &&
          (!t.module || !enabled || enabled.size === 0 || enabled.has(t.module)),
      ),
    [can, enabled],
  );
  const tools = available.filter(
    (t) => (!group || t.category === group) && matches(t.key, t.title, t.hint),
  );
  if (order === 'name') tools.sort((a, b) => a.title.localeCompare(b.title));
  const hookTotal = hooks.data?.total;
  const liveKeys = keys.data?.filter((k) => !isKeyExpired(k)).length;
  const metaFor = (key: string): string | undefined => {
    if (key === 'api-keys' && liveKeys !== undefined) return formatCount(liveKeys);
    if (key === 'webhooks' && hookTotal !== undefined) return formatCount(hookTotal);
    if (key === 'sso' && sso.data) return sso.data.enabled ? 'On' : 'Off';
    return undefined;
  };

  return (
    <ErpPage
      size="default"
      icon={PlugIcon}
      eyebrow="Workspace"
      title="Integrations"
      description="Services the workspace can use, and the tools that connect it to the rest of your business."
      actions={
        <RefreshButton
          loading={delivery.loading || keys.loading || hooks.loading || sso.loading}
          onClick={() => {
            delivery.reload();
            keys.reload();
            hooks.reload();
            sso.reload();
          }}
          updatedAt={[
            delivery.updatedAt,
            ...(keysOn ? [keys.updatedAt] : []),
            ...(hooksOn ? [hooks.updatedAt, sso.updatedAt] : []),
          ]}
        />
      }
    >
      <ErpStack>
        <KpiRow
          label="Integrations at a glance"
          className="xl:grid-cols-5"
          busy={delivery.loading || keys.loading || hooks.loading || sso.loading}
        >
          {bootstrap.data ? (
            <StatTile
              label="Apps on"
              value={enabled && enabled.size > 0 ? formatCount(enabled.size) : '—'}
              hint="Enabled for the workspace"
            />
          ) : (
            <StatTileSkeleton />
          )}
          {keysOn &&
            (keys.data ? (
              <StatTile
                label="API keys"
                value={formatCount(liveKeys ?? 0)}
                hint={`${formatCount(keys.data.length)} issued`}
              />
            ) : keys.error ? (
              <StatTile label="API keys" value="—" hint="Could not load" />
            ) : (
              <StatTileSkeleton />
            ))}
          {hooksOn &&
            (hookTotal !== undefined ? (
              <StatTile
                label="Webhooks"
                value={formatCount(hookTotal)}
                hint="Registered endpoints"
              />
            ) : !hooks.loading ? (
              <StatTile
                label="Webhooks"
                value="—"
                hint={hooks.error ? 'Could not load' : 'Count unavailable'}
              />
            ) : (
              <StatTileSkeleton />
            ))}
          {hooksOn &&
            (sso.data ? (
              <StatTile
                label="Single sign-on"
                value={sso.data.enabled ? 'On' : 'Off'}
                hint={
                  sso.data.enabled
                    ? sso.data.providerLabel || 'Identity provider'
                    : 'Password sign-in'
                }
                tone={sso.data.enabled ? 'good' : 'neutral'}
              />
            ) : !sso.loading ? (
              <StatTile label="Single sign-on" value="—" hint="Could not load" />
            ) : (
              <StatTileSkeleton />
            ))}
          {delivery.data && (
            <StatTile
              label="Email delivery"
              value={delivery.data.email ? 'Ready' : 'Off'}
              hint={delivery.data.email ? 'Invitations and alerts send' : 'Messages are not sent'}
              tone={delivery.data.email ? 'good' : 'warn'}
            />
          )}
        </KpiRow>

        <ErpColumns template="minmax(0, 1fr) minmax(0, 1.3fr)">
          <ErpSection
            title="Platform services"
            icon={PlugIcon}
            description="Email, sign-on and AI as the platform provides them, and the company’s own text message account."
            padded
            landmark
          >
            {delivery.error && !delivery.data ? (
              <LoadFailed
                bare
                title="Service status could not load"
                error={delivery.error}
                onRetry={delivery.reload}
              />
            ) : !delivery.data ? (
              <div className="flex flex-col gap-2" role="status" aria-label="Checking services">
                {[0, 1, 2, 3].map((n) => (
                  <Skeleton key={n} className="h-10 w-full" />
                ))}
              </div>
            ) : (
              <ul
                aria-label="Platform services"
                className="m-0 flex list-none flex-col divide-y divide-edge p-0"
              >
                <ServiceRow
                  icon={MailIcon}
                  name="Email"
                  ready={delivery.data.email}
                  message={
                    delivery.data.email
                      ? 'Invitations and notifications are delivered.'
                      : delivery.data.emailMessage || 'Outbound email is not configured.'
                  }
                />
                {hooksOn && (
                  <ServiceRow
                    icon={MessageSquareTextIcon}
                    name="Text messages"
                    {...textStatus(texts.data ?? undefined, Boolean(texts.error))}
                    link={{
                      to: erpModulePath('settings', 'texts'),
                      label: 'Text message settings',
                    }}
                  />
                )}
                <ServiceRow
                  icon={ShieldCheckIcon}
                  name="Platform sign-on"
                  ready={delivery.data.oidc}
                  message={
                    delivery.data.oidc
                      ? 'Platform single sign-on is available.'
                      : delivery.data.oidcMessage || 'Password sign-in remains available.'
                  }
                />
                <ServiceRow
                  icon={BotIcon}
                  name="AI insights"
                  ready={delivery.data.ai}
                  message={
                    delivery.data.ai
                      ? 'AI insights and assistants are available.'
                      : delivery.data.aiMessage || 'AI insights are not configured.'
                  }
                />
              </ul>
            )}
          </ErpSection>
          <ErpSection
            title="Connect and automate"
            icon={WorkflowIcon}
            count={available.length}
            padded
            landmark
          >
            <ErpStack tight>
              <ErpToolbar
                label="Integration tools"
                start={
                  <SearchField
                    value={search}
                    onChange={setSearch}
                    label="Find a tool"
                    placeholder="Find a tool"
                    slashFocus
                    onClear={() => setSearch('')}
                  />
                }
                end={
                  <>
                    <span className={cn(chromeText.xs, 'text-ink3 tabular-nums')} role="status">
                      {showingOf(tools.length, available.length, 'tool')}
                    </span>
                    <select
                      aria-label="Integration category"
                      value={group}
                      onChange={(e) =>
                        setGroup(
                          e.target.value === 'data' ||
                            e.target.value === 'automation' ||
                            e.target.value === 'access'
                            ? e.target.value
                            : null,
                        )
                      }
                    >
                      <option value="">All categories</option>
                      <option value="automation">Automation</option>
                      <option value="data">Apps and data</option>
                      <option value="access">Access</option>
                    </select>
                    <select
                      aria-label="Integration order"
                      value={order}
                      onChange={(e) => setOrder(e.target.value === 'name' ? 'name' : null)}
                    >
                      <option value="">Recommended order</option>
                      <option value="name">Name A–Z</option>
                    </select>
                    {tools.length > 0 && (
                      <CopyButton
                        label="Copy visible integration links"
                        value={tools.map((tool) => tool.title + ' — ' + tool.to).join('\n')}
                      />
                    )}
                    <ViewToggle
                      label="Show tools as"
                      options={VIEW_OPTIONS}
                      value={view}
                      onChange={setView}
                    />
                  </>
                }
              />
              {tools.length === 0 && available.length > 0 ? (
                <NoMatches
                  bare
                  query={search}
                  onClear={() => {
                    setSearch('');
                    setGroup(null);
                  }}
                  clearLabel="Clear the search"
                  title="No tool matches"
                  hint="Try another word."
                />
              ) : tools.length === 0 ? (
                <EmptyState
                  icon={<PlugIcon />}
                  title="No tools for your role"
                  hint="Ask a workspace admin for access to API keys or webhooks."
                />
              ) : view === 'list' ? (
                <ul
                  aria-label="Tools"
                  className="m-0 list-none divide-y divide-edge rounded-[var(--radius)] border border-edge p-0"
                >
                  {tools.map((tool) => (
                    <ToolRow key={tool.key} tool={tool} meta={metaFor(tool.key)} />
                  ))}
                </ul>
              ) : (
                <ErpGrid as="ul" min="15rem" label="Tools">
                  {tools.map((tool) => (
                    <li key={tool.key} className="min-w-0">
                      <HubLink
                        to={tool.to}
                        icon={tool.icon}
                        title={tool.title}
                        hint={tool.hint}
                        meta={metaFor(tool.key)}
                      />
                    </li>
                  ))}
                </ErpGrid>
              )}
            </ErpStack>
          </ErpSection>
        </ErpColumns>
      </ErpStack>
    </ErpPage>
  );
}
