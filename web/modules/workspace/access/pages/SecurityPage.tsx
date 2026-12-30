import { Link } from 'react-router-dom';
import { FingerprintIcon, ShieldCheckIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { formatCount, readTimeOf } from '@erp/kit/format';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { useErpBootstrap, useErpCan, useErpRole, useErpSession } from '@erp/hooks/useErpSession';
import { useErpCurrentWorkspace } from '@erp/hooks/useErpWorkspaces';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpStack } from '@erp/components/PageKit';
import { RefreshButton } from '@erp/components/RefreshButton';
import { StatTile, StatTileSkeleton } from '@erp/components/charts/StatParts';
import { KpiRow } from '@erp/components/HubParts';
import { AuditLinks } from '../components/AuditLinks';
import { getIpAllowlist, getMfaPolicy, getSsoConfig } from '../lib/workspace';
import { canDeleteWorkspace, isWorkspaceOwner, MFA_OPTIONS } from '../lib/workspaceAdmin';
import { useErpAuthMode } from '../lib/authMode';
import { LinearBitsSignInPanel } from '../components/LinearBitsSignInPanel';
import { DangerZoneSection } from './SecurityDangerZone';
import { WorkspaceCopySection } from './SecurityWorkspaceCopy';
import { AllowlistSection, MfaSection } from './SecuritySignInSections';
import { PosSection } from './SecurityTillSection';
import { LogRetentionSection } from './SecurityLogSection';
import { SignInRulesSection } from './SecuritySignInRules';

/**
 * `/erp/access/security` (linear-erp workspace Security and settings
 * security): two-step sign-in, the address allow-list, till security, and how
 * long the audit log is kept. The owner also takes a copy of the workspace here,
 * or deletes it.
 * Only a workspace owner changes how the whole workspace signs in.
 */
export default function SecurityPage() {
  const can = useErpCan();
  const session = useErpSession();
  const bootstrap = useErpBootstrap();
  const currentWorkspace = useErpCurrentWorkspace();
  const tenantId = session.status === 'ready' ? session.selection.tenantId : '';
  const role = useErpRole();
  const owner = isWorkspaceOwner(role);
  const enabled = bootstrap.data?.enabledModules;
  const posOn = !enabled || enabled.size === 0 || enabled.has('pos');
  const showPos = posOn && can('pos:manage');
  const linearbits = useErpAuthMode() === 'linearbits';
  const mfa = useErpResource('access:security:mfa', getMfaPolicy);
  const list = useErpResource(tenantId ? `access:security:allowlist:${tenantId}` : null, (signal) =>
    getIpAllowlist(tenantId, signal),
  );
  const sso = useErpResource(linearbits ? null : 'access:sso', getSsoConfig);
  const mfaOption = MFA_OPTIONS.find((o) => o.value === mfa.data);
  const mfaLabel = mfaOption?.label;
  const canEditRules = owner && can('settings:configure');
  const channels = [list.data?.enforceOnWeb && 'web', list.data?.enforceOnApi && 'API'].filter(
    Boolean,
  );

  return (
    <ErpPage
      size="default"
      icon={ShieldCheckIcon}
      eyebrow="Workspace"
      title="Security"
      description={
        owner
          ? 'How people and tills get into the workspace.'
          : 'How people and tills get into the workspace. Only the workspace owner changes sign-in rules.'
      }
      actions={
        <RefreshButton
          loading={mfa.loading || list.loading || sso.loading}
          onClick={() => {
            invalidateErpResources('access:security:');
            sso.reload();
          }}
          updatedAt={[readTimeOf(mfa), readTimeOf(list), readTimeOf(sso)]}
        />
      }
    >
      <ErpStack className="mx-auto w-full max-w-5xl">
        <KpiRow
          label="Security at a glance"
          className="xl:grid-cols-4"
          busy={mfa.loading || list.loading || sso.loading}
        >
          {linearbits ? (
            <StatTile
              label="Sign-in"
              value="LinearBits"
              tone="good"
              hint="Each person's own account"
            />
          ) : mfa.data ? (
            <StatTile
              label="Two-step sign-in"
              value={mfaLabel ?? 'Unknown'}
              tone={mfa.data === 'off' || !mfaOption ? 'warn' : 'good'}
              hint={mfaOption?.hint ?? 'Check the saved policy'}
            />
          ) : mfa.error ? (
            <StatTile label="Two-step sign-in" value="—" hint="Could not load" />
          ) : (
            <StatTileSkeleton />
          )}
          {list.data ? (
            <StatTile
              label="Allowed ranges"
              value={formatCount(list.data.allowedCidrs.length)}
              hint={
                channels.length === 0
                  ? 'No enforcement'
                  : list.data.allowedCidrs.length === 0
                    ? 'Enforcement enabled with no ranges'
                    : `Enforced for ${channels.join(' and ')}`
              }
              tone={
                channels.length === 0
                  ? 'neutral'
                  : list.data.allowedCidrs.length === 0
                    ? 'warn'
                    : 'good'
              }
            />
          ) : list.error ? (
            <StatTile label="Allowed ranges" value="—" hint="Could not load" />
          ) : (
            <StatTileSkeleton />
          )}
          {linearbits ? null : sso.data ? (
            <StatTile
              label="Single sign-on"
              value={sso.data.enabled ? 'On' : 'Off'}
              hint={
                sso.data.enabled ? sso.data.providerLabel || 'Identity provider' : 'Passwords only'
              }
              tone={sso.data.enabled ? 'good' : 'neutral'}
            />
          ) : sso.error ? (
            <StatTile label="Single sign-on" value="—" hint="Could not load" />
          ) : (
            <StatTileSkeleton />
          )}
          <StatTile
            label="Sign-in rules"
            value={canEditRules ? 'You can edit' : 'Read only'}
            hint={
              canEditRules
                ? 'You own this workspace'
                : owner
                  ? 'Settings permission required'
                  : 'The workspace owner edits them'
            }
          />
        </KpiRow>
        {!owner && (
          <p className={cn(chromeText.xs, 'flex items-center gap-1.5 text-ink3')}>
            <FingerprintIcon aria-hidden="true" className="size-3.5" />
            You can read these settings. Ask the workspace owner to change them.
          </p>
        )}
        {linearbits ? (
          <>
            <LinearBitsSignInPanel
              stored={
                mfa.data && mfa.data !== 'off'
                  ? `A two-step sign-in policy (${mfaLabel ?? mfa.data}) is saved for this workspace. It is kept, but it does not apply while people sign in with LinearBits.`
                  : undefined
              }
            />
            <SignInRulesSection canEdit={canEditRules} />
          </>
        ) : (
          <MfaSection canEdit={canEditRules} />
        )}
        {tenantId && (
          <AllowlistSection tenantId={tenantId} canEdit={owner && can('settings:update')} />
        )}
        {!linearbits && (
          <p className={cn(chromeText.xs, 'text-ink3')}>
            {'Signing in through your identity provider is set up under '}
            <Link
              to={erpModulePath('access', 'sso')}
              className={cn(focusRing, 'font-medium text-[var(--eh-ink)] hover:underline')}
            >
              Single sign-on
            </Link>
            .
          </p>
        )}
        {showPos && <PosSection canEdit={owner} />}
        <LogRetentionSection canEdit={canEditRules} />
        {canDeleteWorkspace(role) && can('settings:configure') && (
          <>
            <WorkspaceCopySection />
            {currentWorkspace?.tenantName && (
              <DangerZoneSection workspaceName={currentWorkspace.tenantName} />
            )}
          </>
        )}
        <AuditLinks />
      </ErpStack>
    </ErpPage>
  );
}
