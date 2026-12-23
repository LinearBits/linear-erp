import { ClockAlertIcon, RefreshCwIcon, WifiIcon, WifiOffIcon, XIcon } from 'lucide-react';
import { Admonition, cn, focusRing } from '@linearbits/sdk/ui';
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
  const onPosSell =
    typeof window !== 'undefined' && /^\/erp\/pos(?:\/|$)/.test(window.location.pathname);

  if (!showOffline && !showWsReconnecting && !showReconnected && !showClockSkew) {
    return null;
  }

  return (
    <div
      data-print="hide"
      className="flex shrink-0 flex-col gap-1.5 border-b border-border-default bg-surface-75 px-3 py-1.5 sm:px-4"
    >
      {showOffline && (
        <Admonition
          type={onPosSell ? 'warning' : 'destructive'}
          role="alert"
          icon={<WifiOffIcon aria-hidden="true" className="size-3.5" />}
          title="You’re offline."
          description={
            onPosSell
              ? 'Cash & card sales stay queued on this device and sync automatically when reconnected. Back-office changes wait until online.'
              : 'Changes cannot be saved until your connection returns.'
          }
          className="px-3 py-2"
          actions={
            <button
              tabIndex={checkingConnection ? -1 : 0}
              type="button"
              disabled={checkingConnection}
              onClick={() => void retryConnection()}
              className={cn(
                focusRing,
                'inline-flex items-center gap-1 rounded-[var(--radius)] border border-bad/40 bg-surface-100 px-2 py-1 text-xs font-medium text-ink hover:bg-surface-200 disabled:opacity-50',
              )}
            >
              <RefreshCwIcon
                aria-hidden="true"
                className={cn('size-3', checkingConnection && 'animate-spin')}
              />
              {checkingConnection ? 'Checking…' : 'Retry'}
            </button>
          }
        />
      )}

      {showWsReconnecting && (
        <Admonition
          type="warning"
          role="status"
          icon={
            <span
              aria-hidden="true"
              className="erp-pulse-ring size-2 shrink-0 rounded-full bg-current"
            />
          }
          title="Live updates disconnected — reconnecting…"
          className="px-3 py-1.5"
        />
      )}

      {showReconnected && (
        <Admonition
          type="success"
          role="status"
          icon={<WifiIcon aria-hidden="true" className="size-3.5" />}
          title="Connection restored."
          className="px-3 py-1.5"
        />
      )}

      {showClockSkew && (
        <Admonition
          type="warning"
          role="status"
          icon={<ClockAlertIcon aria-hidden="true" className="size-3.5" />}
          title={`Your device clock appears off by about ${clockSkew.driftMinutes} ${clockSkew.driftMinutes === 1 ? 'minute' : 'minutes'}.`}
          description="Sync your system clock to avoid timestamp or session issues."
          className="px-3 py-2"
          actions={
            <button
              tabIndex={0}
              type="button"
              aria-label="Dismiss clock warning"
              onClick={dismissClockSkew}
              className={cn(
                focusRing,
                'grid size-6 shrink-0 place-items-center rounded text-ink3 hover:bg-surface-200 hover:text-ink',
              )}
            >
              <XIcon aria-hidden="true" className="size-3.5" />
            </button>
          }
        />
      )}
    </div>
  );
}
