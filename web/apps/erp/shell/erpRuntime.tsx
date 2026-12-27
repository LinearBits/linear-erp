import type { ReactNode } from 'react';
import { ServerOffIcon } from 'lucide-react';
import { EmptyState } from '@linearbits/sdk/ui';
import { isFeatureEnabled } from '@/lib/siteConfig';
import { useSiteConfig } from '@/platform/config/siteConfigContext';
import type { ErpWorkspacesResponse } from '@erp/platform/bridgeApi';

/**
 * Whether this server mounted the embedded ERP runtime. `erp` is derived from
 * the mount, so it is off whenever `/api/v1` would answer 503. The `/erp` shell
 * stays open either way: personal modules and the public site need no runtime.
 */
export function useErpRuntimeMounted(): boolean {
  const { config, configTrusted } = useSiteConfig();
  return isFeatureEnabled(config, 'erp', { configTrusted });
}

export function useWorkspaceCreation(directory?: ErpWorkspacesResponse | null) {
  const { config, configTrusted } = useSiteConfig();
  const selfServe = isFeatureEnabled(config, 'erp_self_serve_workspaces', { configTrusted });
  return {
    selfServe,
    canCreate: Boolean(
      directory?.canCreateWorkspace && (directory.canLaunchPlatformAdmin || selfServe),
    ),
  };
}

/** Shown instead of a screen that needs company workspaces while the runtime is off. */
export function ErpRuntimeUnavailable({
  feature,
  action,
}: {
  readonly feature: string;
  readonly action?: ReactNode;
}) {
  return (
    <div className="flex flex-1 items-center justify-center p-8">
      <EmptyState
        titleAs="h1"
        icon={<ServerOffIcon />}
        title={`${feature} isn't available yet`}
        hint="Company workspaces aren't switched on for LinearBits yet. Learning, Jobs, and your personal tools keep working."
        action={action}
      />
    </div>
  );
}
