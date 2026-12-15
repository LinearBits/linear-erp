import { ClockAlert, RefreshCw, Wifi, WifiOff, X } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { useErpResilience } from '@erp/hooks/useErpResilience';

/**
 * Unified top-of-shell operational resilience notices (ported from archived
 * linear-erp `OfflineConnectivityBanner` and `ClockSkewBanner`, plus live
 * WebSocket reconnect feedback).
 */
export function ErpResilienceBanners({
  wsDisconnected = false,
}: {
  /** True only when an active workspace socket dropped and is reconnecting. */
  readonly wsDisconnected?: boolean | undefined;
}) {
  const {
    isOnline,
    checkingConnection,
    reconnectedRecently,
    retryConnection,
    clockSkew,
    showClockSkew,
    dismissClockSkew,
  } = useErpResilience();

  const showOffline = !isOnline;
  const showWsReconnecting = isOnline && wsDisconnected;
  const showReconnected = isOnline && !wsDisconnected && reconnectedRecently;

  if (!showOffline && !showWsReconnecting && !showReconnected && !showClockSkew) {
    return null;
  }

  return (
    <div
      data-print="hide"
      className="flex shrink-0 flex-col gap-1 border-b border-edge bg-panel2 px-3 py-1.5 sm:px-4"
    >
      {showOffline && (
        <div
          role="alert"
          className={cn(
            chromeText.xs,
            'flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-bad/40 bg-badbg px-3 py-1.5 text-bad',
          )}
        >
          <div className="flex min-w-0 items-center gap-2">
            <WifiOff aria-hidden="true" className="size-3.5 shrink-0" />
            <span className="font-semibold">You’re offline.</span>
            <span className="text-ink2">
              Changes cannot be saved until your connection returns.
            </span>
          </div>
          <button
            type="button"
            disabled={checkingConnection}
            onClick={() => void retryConnection()}
            className={cn(
              focusRing,
              'inline-flex items-center gap-1 rounded border border-bad/40 bg-panel px-2 py-0.5 font-medium text-ink hover:bg-panel2 disabled:opacity-50',
            )}
          >
            <RefreshCw
              aria-hidden="true"
              className={cn('size-3', checkingConnection && 'animate-spin')}
            />
            {checkingConnection ? 'Checking…' : 'Retry'}
          </button>
        </div>
      )}

      {showWsReconnecting && (
        <div
          role="status"
          className={cn(
            chromeText.xs,
            'flex items-center gap-2 rounded-[var(--radius)] border border-warn/40 bg-warnbg px-3 py-1 text-warn',
          )}
        >
          <span
            aria-hidden="true"
            className="erp-pulse-ring size-2 shrink-0 rounded-full bg-current"
          />
          <span className="font-medium">Live updates disconnected — reconnecting…</span>
        </div>
      )}

      {showReconnected && (
        <div
          role="status"
          className={cn(
            chromeText.xs,
            'flex items-center gap-2 rounded-[var(--radius)] border border-good/35 bg-goodbg px-3 py-1 text-good',
          )}
        >
          <Wifi aria-hidden="true" className="size-3.5 shrink-0" />
          <span className="font-medium">Connection restored.</span>
        </div>
      )}

      {showClockSkew && (
        <div
          role="status"
          className={cn(
            chromeText.xs,
            'flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-warn/40 bg-warnbg px-3 py-1.5 text-warn',
          )}
        >
          <div className="flex min-w-0 items-center gap-2">
            <ClockAlert aria-hidden="true" className="size-3.5 shrink-0" />
            <span className="font-semibold">
              Your device clock appears off by about {clockSkew.driftMinutes}{' '}
              {clockSkew.driftMinutes === 1 ? 'minute' : 'minutes'}.
            </span>
            <span className="text-ink2">
              Sync your system clock to avoid timestamp or session issues.
            </span>
          </div>
          <button
            type="button"
            aria-label="Dismiss clock warning"
            onClick={dismissClockSkew}
            className={cn(
              focusRing,
              'grid size-6 shrink-0 place-items-center rounded text-ink3 hover:bg-panel2 hover:text-ink',
            )}
          >
            <X aria-hidden="true" className="size-3.5" />
          </button>
        </div>
      )}
    </div>
  );
}
