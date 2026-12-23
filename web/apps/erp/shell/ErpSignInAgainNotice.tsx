import { useEffect } from 'react';
import { KeyRoundIcon } from 'lucide-react';
import { Admonition, Btn } from '@linearbits/sdk/ui';
import { registerAccountSessionRefresh } from '@/lib/session/accountSession';
import { openAuthDialog } from '@/platform/session/authDialogStore';
import { ERP_PATHS } from '@erp/erpPaths';
import { ButtonLink } from '@erp/components/ButtonLink';
import { clearSignInRefusal, useSignInRefusal } from '@erp-platform/api/signInRefusal';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';

function readAgain(): void {
  clearSignInRefusal();
  invalidateErpResources('');
}

/**
 * The open workspace does not accept how, or how long ago, this person signed
 * in to LinearBits. The page behind it stays as it is, so nothing typed is lost.
 */
export function ErpSignInAgainNotice({ tenantId }: { readonly tenantId: string | null }) {
  const refusal = useSignInRefusal(tenantId);
  const refused = refusal !== null;
  // A new sign-in of the same account, here or in another tab.
  useEffect(() => (refused ? registerAccountSessionRefresh(readAgain) : undefined), [refused]);
  if (!refusal) return null;
  return (
    <div
      data-print="hide"
      className="flex shrink-0 flex-col border-b border-border-default bg-surface-75 px-3 py-1.5 sm:px-4"
    >
      <Admonition
        type="warning"
        role="alert"
        icon={<KeyRoundIcon aria-hidden="true" className="size-3.5" />}
        title="Sign in again to use this workspace"
        description={refusal.message}
        className="px-3 py-2"
        actions={
          <>
            <Btn
              size="sm"
              variant="primary"
              onClick={() =>
                openAuthDialog({ tab: 'login', source: 'erp-sign-in-again', signInAgain: true })
              }
            >
              Sign in again
            </Btn>
            <Btn size="sm" variant="ghost" onClick={readAgain}>
              Try again
            </Btn>
            <ButtonLink size="sm" variant="ghost" to={ERP_PATHS.workspaces}>
              Other workspaces
            </ButtonLink>
          </>
        }
      />
    </div>
  );
}
