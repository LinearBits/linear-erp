import { useEffect, useRef } from 'react';
import { currentSessionOwner, resetErpSession } from '@erp-platform/api/session';
import { pickInitialWorkspace } from '@erp/platform/initialWorkspace';
import { useErpSession } from './useErpSession';
import { useErpWorkspaces, usePadAccountId } from './useErpWorkspaces';

/**
 * Connects a signed-in LinearBits account to its remembered / primary ERP
 * workspace (unless in Personal Mode), usable both inside `WorkspaceGate` and
 * in the standalone Unified ERP Rail.
 */
export function useAutoWorkspaceConnect() {
  const account = usePadAccountId();
  const session = useErpSession();
  const directory = useErpWorkspaces({ background: true });
  const autoOpened = useRef<string | null>(null);

  useEffect(() => {
    if (account.loading) return;
    const owner = currentSessionOwner();
    if (owner !== null && owner !== account.id) {
      autoOpened.current = null;
      resetErpSession();
    }
  }, [account.id, account.loading]);

  const { open } = directory;
  const list = directory.data?.workspaces;
  useEffect(() => {
    if (!account.id || !list || session.status !== 'idle' || autoOpened.current === account.id)
      return;
    autoOpened.current = account.id;
    const initial = pickInitialWorkspace(list, account.id);
    if (initial) open(initial);
  }, [account.id, list, session.status, open]);

  return { account, session, directory };
}
