import { useEffect, useRef } from 'react';
import type { ErpRecord } from '@erp/kit/entity';
import { useQueryParam } from '@erp/hooks/useQueryParam';
import { useTillHold } from '../lib/tillHold';
import { useOpenTills } from '../lib/usePos';

/**
 * The till this window rings up on, kept in the address. Nobody rings a sale
 * into a colleague's drawer: their till only closes, or shows its report.
 */
export function useTillInHand({
  terminalRegisterId,
  onChanged,
}: {
  readonly terminalRegisterId?: string | undefined;
  /** Another till, or none, was picked by hand. */
  readonly onChanged: () => void;
}) {
  const [tillId, setTill] = useQueryParam('till', '');
  const tills = useOpenTills();
  const holdOf = useTillHold();
  const picked = tills.data?.items.find((s) => s.id === tillId) ?? null;
  const colleague = picked && holdOf(picked) !== 'run' ? picked : null;
  // Smart Auto-Launch: on a paired terminal resume the terminal's till; on web
  // ERP, if the cashier has exactly one runnable open till (and didn't manually
  // leave), jump straight into the live register without a picker detour.
  const resumed = useRef(false);
  const manualLeave = useRef(false);
  const ownTillId = terminalRegisterId
    ? tills.data?.items.find((s) => s['register_id'] === terminalRegisterId)?.id
    : (() => {
        const runnable = (tills.data?.items ?? []).filter((s) => holdOf(s) === 'run');
        return runnable.length === 1 ? runnable[0]?.id : undefined;
      })();
  useEffect(() => {
    if (resumed.current || manualLeave.current || typeof ownTillId !== 'string') return;
    resumed.current = true;
    if (!picked) setTill(ownTillId);
  }, [ownTillId, picked, setTill]);
  return {
    picked,
    colleague,
    session: colleague ? null : picked,
    /** Whether a colleague's till may be closed here. */
    closesColleague: colleague !== null && holdOf(colleague) === 'close',
    /** The till in the address is no longer open. */
    gone: tillId !== '' && !colleague && !!tills.data && !tills.loading,
    pick: (next: ErpRecord) => {
      if (typeof next.id !== 'string') return;
      manualLeave.current = false;
      setTill(next.id, { push: true });
      onChanged();
    },
    leave: () => {
      manualLeave.current = true;
      setTill(null, { push: true });
      onChanged();
    },
    closed: () => {
      setTill(null);
      tills.reload();
    },
  };
}
