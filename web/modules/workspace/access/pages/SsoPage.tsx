import { FingerprintIcon, KeySquareIcon } from 'lucide-react';
import { chromeText, cn, Skeleton } from '@linearbits/sdk/ui';
import { formatCount } from '@erp/kit/format';
import { KpiStripSkeleton, LoadFailed as RefreshFailed } from '@erp/components/CommerceBlocks';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { useErpCan, useErpRole } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import { getSsoConfig } from '../lib/workspace';
import { isWorkspaceOwner } from '../lib/workspaceAdmin';
import { useErpAuthMode } from '../lib/authMode';
import { LinearBitsSignInPanel } from '../components/LinearBitsSignInPanel';
import { SettingsSection } from '../components/SettingsSection';
import { hostOf } from '../lib/format';
import { SsoForm } from './SsoForm';

/**
 * `/erp/access/sso` (linear-erp `WorkspaceSettingsSSO`): the workspace's own
 * OpenID Connect provider for direct sign-in. Only the workspace owner
 * changes it; opening the workspace from LinearBits uses the LinearBits account.
 */
function WorkspaceSsoPage() {
  const can = useErpCan();
  const owner = isWorkspaceOwner(useErpRole());
  const sso = useErpResource('access:sso', getSsoConfig);
  const s = sso.data;

  return (
    <ErpPage
      size="default"
      icon={KeySquareIcon}
      eyebrow="Workspace"
      title="Single sign-on"
      description="Let people sign in to the workspace directly with their company identity provider. Opening it from LinearBits keeps using your LinearBits account."
      actions={
        <RefreshButton loading={sso.loading} onClick={sso.reload} updatedAt={sso.updatedAt} />
      }
    >
      <ErpStack className="mx-auto w-full max-w-4xl">
        {sso.error && !s ? (
          <LoadFailed
            title="Single sign-on could not load"
            error={sso.error}
            onRetry={sso.reload}
          />
        ) : (
          <>
            {sso.data && sso.lastError && (
              <RefreshFailed
                quiet
                what="single sign-on"
                error={sso.lastError}
                onRetry={sso.reload}
              />
            )}
            {s ? (
              <KpiRow
                label="Single sign-on at a glance"
                className="xl:grid-cols-4"
                busy={sso.loading}
              >
                <StatTile
                  label="Status"
                  value={s.enabled ? 'On' : 'Off'}
                  tone={s.enabled ? 'good' : 'neutral'}
                  hint={s.enabled ? 'Accepting sign-ins' : 'Passwords only'}
                />
                <StatTile
                  label="Provider"
                  value={s.providerLabel || '—'}
                  hint={s.issuer ? hostOf(s.issuer) : 'Not set'}
                />
                <StatTile
                  label="Allowed domains"
                  value={formatCount(s.domainAllowlist.length)}
                  hint={s.domainAllowlist[0] ?? 'None yet'}
                />
                <StatTile
                  label="Client secret"
                  value={s.hasClientSecret ? 'Saved' : 'Missing'}
                  tone={s.hasClientSecret ? 'good' : 'warn'}
                  hint="Stored encrypted"
                />
              </KpiRow>
            ) : (
              <KpiStripSkeleton count={4} />
            )}
            {!owner && (
              <p className={cn(chromeText.xs, 'text-ink3')}>
                Only the workspace owner changes single sign-on: it decides how every company signs
                in.
              </p>
            )}
            <SettingsSection
              title="Identity provider"
              icon={FingerprintIcon}
              description="An OpenID Connect provider: its issuer, client and the email domains it may sign in."
              rows={Boolean(s)}
            >
              {!s ? (
                <div
                  className="flex flex-col gap-2"
                  role="status"
                  aria-label="Loading the identity provider"
                >
                  <Skeleton className="h-12 w-full" />
                  <Skeleton className="h-24 w-full" />
                </div>
              ) : (
                <SsoForm
                  key={`${s.enabled}|${s.issuer}|${s.clientId}|${s.hasClientSecret}|${s.domainAllowlist.join(',')}|${s.trustProviderEmail}|${s.providerLabel}`}
                  saved={s}
                  canEdit={owner && can('settings:configure')}
                />
              )}
            </SettingsSection>
          </>
        )}
      </ErpStack>
    </ErpPage>
  );
}

/** LinearBits sign-in: no workspace provider applies; a saved one is kept and named. */
function LinearBitsSsoPage() {
  const sso = useErpResource('access:sso', getSsoConfig);
  const s = sso.data;
  const saved = s && (s.enabled || s.issuer || s.clientId);
  return (
    <ErpPage
      size="default"
      icon={KeySquareIcon}
      eyebrow="Workspace"
      title="Single sign-on"
      description="People open this workspace with their LinearBits account."
    >
      <ErpStack className="mx-auto w-full max-w-4xl">
        <LinearBitsSignInPanel
          stored={
            saved
              ? `A single sign-on provider${s.providerLabel ? ` (${s.providerLabel})` : ''} is saved for this workspace. It is kept, but it does not apply while people sign in with LinearBits.`
              : undefined
          }
        />
      </ErpStack>
    </ErpPage>
  );
}

export default function SsoPage() {
  const mode = useErpAuthMode();
  return mode === 'linearbits' ? <LinearBitsSsoPage /> : <WorkspaceSsoPage />;
}
