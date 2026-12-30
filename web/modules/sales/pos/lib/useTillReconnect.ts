import { useEffect, useEffectEvent, useLayoutEffect, useRef } from 'react';
import { ErpApiError } from '@erp-platform/api/http';
import { currentSelection } from '@erp-platform/api/session';
import { companyDetails } from './offlineReceipt';
import { CATALOG_REFRESH_MS, downloadPosCatalog } from './posCatalogReads';
import { cashierPinLogin, type CashierSignIn } from './terminalAuth';

const RETRY_MS = 15_000;

/** Runs `attempt` now and then, and whenever the network returns, one at a time. */
function useRetries(on: boolean, attempt: (isActive: () => boolean) => Promise<void>): void {
  const run = useEffectEvent(attempt);
  const inFlight = useRef<{ pending: boolean } | null>(null);
  useLayoutEffect(() => {
    if (!on) return undefined;
    const tick = () => {
      if (inFlight.current) {
        inFlight.current.pending = true;
        return;
      }
      const request = { pending: false };
      inFlight.current = request;
      void run(() => inFlight.current === request).finally(() => {
        if (inFlight.current !== request) return;
        inFlight.current = null;
        if (request.pending) tick();
      });
    };
    window.addEventListener('online', tick);
    const timer = window.setInterval(tick, RETRY_MS);
    return () => {
      inFlight.current = null;
      window.removeEventListener('online', tick);
      window.clearInterval(timer);
    };
  }, [on]);
}

/**
 * Brings a till that was opened without a connection back to the server. A
 * cashier selling (`awaiting`) is signed in with the PIN they typed, without a
 * break in the sale; a locked till (`waitingLocked`) reads its staff again.
 */
export function useTillReconnect({
  awaiting,
  waitingLocked,
  signIn,
  onSignedIn,
  onRefused,
  onServerBack,
}: {
  readonly awaiting: boolean;
  readonly waitingLocked: boolean;
  readonly signIn: () => { readonly pin: string; readonly userId?: string | undefined };
  readonly onSignedIn: (next: CashierSignIn) => void;
  /** The server does not take the PIN any more: it was changed, or they left. */
  readonly onRefused: () => void;
  readonly onServerBack: () => void;
}): void {
  useRetries(awaiting, async (isActive) => {
    const input = signIn();
    if (!input.pin) return;
    const stillCurrent = () => {
      const current = signIn();
      return isActive() && current.pin === input.pin && current.userId === input.userId;
    };
    try {
      const next = await cashierPinLogin(input);
      // Locked, or somebody else's turn, while the server was answering.
      if (stillCurrent()) onSignedIn(next);
    } catch (err) {
      const status = err instanceof ErpApiError ? err.status : 0;
      if (status >= 400 && status < 500 && status !== 408 && status !== 429 && stillCurrent()) {
        onRefused();
      }
    }
  });
  useRetries(waitingLocked, async () => onServerBack());
}

function startCatalogRefresh(): () => void {
  const stop = new AbortController();
  const refresh = () => void downloadPosCatalog(stop.signal).catch(() => undefined);
  refresh();
  const companyId = currentSelection()?.companyId;
  if (companyId) void companyDetails(companyId).catch(() => undefined);
  const timer = window.setInterval(refresh, CATALOG_REFRESH_MS / 6);
  window.addEventListener('online', refresh);
  return () => {
    stop.abort();
    window.clearInterval(timer);
    window.removeEventListener('online', refresh);
  };
}

/** Keeps the whole catalog, and what receipts say about the shop, on the device while the till has a connection. */
export function useKeptCatalog(on: boolean): void {
  useEffect(() => (on ? startCatalogRefresh() : undefined), [on]);
}
