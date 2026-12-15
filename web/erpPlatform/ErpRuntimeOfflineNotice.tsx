import type { ReactNode } from 'react';
import { Notice } from '@linearbits/sdk/ui';
import type { ErpRuntimeOfflineReason } from '@/lib/erpPlatform/runtimeStatus';

const DETAIL: Record<ErpRuntimeOfflineReason, string> = {
  disabled:
    'The erp feature flag is off, so every ERP route answers "unavailable". Turn it on in Feature flags to bring ERP Platform Ops back.',
  'not-mounted':
    'This server started without the embedded ERP runtime, or the runtime failed to boot. Check System health for the boot error, then redeploy with the ERP environment configured.',
};

/** Shown instead of the console's tabs when `/api/erp/status` says there is no ERP to operate. */
export function ErpRuntimeOfflineNotice({
  reason,
  actions,
}: {
  readonly reason: ErpRuntimeOfflineReason;
  readonly actions?: ReactNode;
}) {
  return (
    <Notice
      badge="Offline"
      badgeTone="warning"
      title="The ERP runtime is not running on this server"
      description={DETAIL[reason]}
      actions={actions}
    />
  );
}
