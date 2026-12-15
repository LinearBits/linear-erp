import { useMemo, type ReactNode } from 'react';
import {
  Bot,
  FileUp,
  KeyRound,
  Mail,
  MessageSquareText,
  Plug,
  Puzzle,
  ShieldCheck,
  Webhook,
  Workflow,
  type LucideIcon,
} from 'lucide-react';
import { Chip, chromeText, cn, EmptyState, RADIUS_CTRL, Skeleton } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount } from '@erp/kit/format';
import { callErpFunction } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpSession } from '@erp/hooks/useErpSession';
import { useQueryText } from '@erp/hooks/useQueryParam';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpColumns, ErpGrid, ErpSection, ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { HubLink, KpiRow, LoadFailed, NoMatches, SearchField } from '@erp/components/HubParts';
import { isKeyExpired, listApiKeys } from '../api';
import { getDeliveryStatus, getSsoConfig } from '../workspace';

interface Tool {
  readonly key: string;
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
    to: erpModulePath('access', 'api-keys'),
    icon: KeyRound,
    title: 'API keys',
    hint: 'Let your own systems read and write workspace data',
    permission: 'apikey:view',
  },
  {
    key: 'webhooks',
    to: erpModulePath('access', 'webhooks'),
    icon: Webhook,
    title: 'Webhooks',
    hint: 'Send sales, stock and other events to another service',
    permission: 'settings:configure',
  },
  {
    key: 'workflows',
    to: erpModulePath('workflow'),
    icon: Workflow,
    title: 'Workflows',
    hint: 'Automate approvals, notifications and follow-ups',
    permission: 'workflows:view',
    module: 'workflow',
  },
  {
    key: 'imports',
    to: erpModulePath('operations', 'imports'),
    icon: FileUp,
    title: 'Imports',
    hint: 'Bring in customers, products and stock from files',
    permission: 'importhistory:view',
  },
  {
    key: 'apps',
    to: erpModulePath('settings', 'apps'),
    icon: Puzzle,
    title: 'Apps',
    hint: 'Turn workspace apps on or off',
    permission: 'plugins:view',
  },
  {
    key: 'sso',
    to: erpModulePath('access', 'sso'),
    icon: ShieldCheck,
    title: 'Single sign-on',
    hint: 'Sign in through your identity provider',
    permission: 'settings:configure',
  },
];

function ServiceRow({
  icon: Icon,
  name,
  ready,
  message,
}: {
  readonly icon: LucideIcon;
  readonly name: string;
  readonly ready: boolean;
  readonly message: ReactNode;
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
      </span>
      <Chip tone={ready ? 'good' : 'warn'} icon={null} className="shrink-0">
        {ready ? 'Ready' : 'Not set up'}
      </Chip>
    </li>
  );
}

/**
 * `/erp/access/integrations` (linear-erp `CompanyHubIntegrations`): the
 * platform services the workspace can use (email, text messages, single
 * sign-on, AI) and the tools that connect it to other systems. The tool
 * search lives in the URL (`?q=`).
 */
export default function IntegrationsPage() {
  const can = useErpCan();
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const companyId = session.status === 'ready' ? session.selection.companyId : undefined;
  const enabled = bootstrap.data?.enabledModules;
  const [search, setSearch] = useQueryText('q');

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
  const sso = useErpResource('access:sso', getSsoConfig);

  const needle = search.trim().toLowerCase();
  const available = useMemo(
    () =>
      TOOLS.filter(
        (t) =>
          can(t.permission) &&
          (!t.module || !enabled || enabled.size === 0 || enabled.has(t.module)),
      ),
    [can, enabled],
  );
  const tools = useMemo(
    () =>
      needle
        ? available.filter((t) => `${t.title} ${t.hint}`.toLowerCase().includes(needle))
        : available,
    [available, needle],
  );
  const hookTotal = hooks.data ? (hooks.data.total ?? hooks.data.items?.length ?? 0) : undefined;
  const liveKeys = keys.data?.filter((k) => !isKeyExpired(k)).length;
  const metaFor = (key: string): string | undefined => {
    if (key === 'api-keys' && liveKeys !== undefined) return formatCount(liveKeys);
    if (key === 'webhooks' && hookTotal !== undefined) return formatCount(hookTotal);
    if (key === 'sso' && sso.data) return sso.data.enabled ? 'On' : 'Off';
    return undefined;
  };

  return (
    <ErpPage
      icon={Plug}
      eyebrow="Workspace"
      title="Integrations"
      description="Services the workspace can use, and the tools that connect it to the rest of your business."
      actions={
        <RefreshButton
          loading={delivery.loading || keys.loading || hooks.loading}
          onClick={() => {
            delivery.reload();
            keys.reload();
            hooks.reload();
            sso.reload();
          }}
          updatedAt={[
            delivery.updatedAt,
            sso.updatedAt,
            ...(keysOn ? [keys.updatedAt] : []),
            ...(hooksOn ? [hooks.updatedAt] : []),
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
          {can('apikey:view') &&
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
          {can('settings:configure') &&
            (hookTotal !== undefined ? (
              <StatTile
                label="Webhooks"
                value={formatCount(hookTotal)}
                hint="Registered endpoints"
              />
            ) : hooks.error ? (
              <StatTile label="Webhooks" value="—" hint="Could not load" />
            ) : (
              <StatTileSkeleton />
            ))}
          {sso.data ? (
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
          ) : sso.error ? (
            <StatTile label="Single sign-on" value="—" hint="Could not load" />
          ) : (
            <StatTileSkeleton />
          )}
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
            icon={Plug}
            description="Email, text messages, sign-on and AI, as the platform provides them."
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
                  icon={Mail}
                  name="Email"
                  ready={delivery.data.email}
                  message={
                    delivery.data.email
                      ? 'Invitations and notifications are delivered.'
                      : delivery.data.emailMessage || 'Outbound email is not configured.'
                  }
                />
                <ServiceRow
                  icon={MessageSquareText}
                  name="Text messages"
                  ready={delivery.data.sms}
                  message={
                    delivery.data.sms
                      ? 'SMS notifications are delivered.'
                      : 'No SMS provider is configured.'
                  }
                />
                <ServiceRow
                  icon={ShieldCheck}
                  name="Platform sign-on"
                  ready={delivery.data.oidc}
                  message={
                    delivery.data.oidc
                      ? 'Platform single sign-on is available.'
                      : delivery.data.oidcMessage || 'Password sign-in remains available.'
                  }
                />
                <ServiceRow
                  icon={Bot}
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
            icon={Workflow}
            count={available.length}
            padded
            landmark
          >
            <ErpStack tight>
              <SearchField
                value={search}
                onChange={setSearch}
                label="Find a tool"
                placeholder="Keys, webhooks, imports…"
                slashFocus
              />
              {tools.length === 0 && needle ? (
                <NoMatches
                  bare
                  query={search}
                  onClear={() => setSearch('')}
                  clearLabel="Clear the search"
                  title="No tool matches"
                  hint="Try another word."
                />
              ) : tools.length === 0 ? (
                <EmptyState
                  icon={<Plug />}
                  title="No tools for your role"
                  hint="Ask a workspace admin for access to API keys or webhooks."
                />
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
