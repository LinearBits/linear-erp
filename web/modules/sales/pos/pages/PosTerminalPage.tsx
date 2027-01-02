import { lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { LIVE_QUERY } from '@erp-platform/api/liveQuery';
import {
  DownloadIcon,
  LockIcon,
  Maximize2Icon,
  Minimize2Icon,
  RefreshCwIcon,
  StoreIcon,
  WifiOffIcon,
} from 'lucide-react';
import { subscribeSessionUnauthorized } from '@linearbits/shared/api/sessionSignal';
import { Btn, Chip, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import {
  clearPosTerminalSession,
  connectPosTerminalSession,
  updatePosTerminalBearerToken,
} from '@erp-platform/api/session';
import { ErpApiError } from '@erp-platform/api/http';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { fetchErpHostContext, type ErpHostContext } from '@erp/platform/bridgeApi';
import { useOnline } from '../components/GiftCardSale';
import { withdrawTillRequests } from '../components/ManagerApproval';
import { TerminalLock } from '../components/TerminalLock';
import { TerminalPairing } from '../components/TerminalPairing';
import { KioskFrame } from '../components/WholeWindow';
import { errorText } from '../lib/errors';
import { fetchIdleMinutes } from '../lib/posApi';
import {
  cashierLogout,
  fetchTerminalRoster,
  refreshCashierSession,
  verifyTerminal,
  type CashierSignIn,
  type PairedTerminal,
  type TerminalCashier,
} from '../lib/terminalAuth';
import { isLikelyOfflineError } from '../lib/offlineQueue';
import { offlineCashiers, unlockOffline } from '../lib/offlineUnlock';
import { lastTill, keepTill, forgetTill, tillSignedIn } from '../lib/keptTill';
import { useFullScreen } from '../lib/useFullScreen';
import { TerminalPerson } from '../lib/tillHold';
import { useIdleLock } from '../lib/useIdleLock';
import { usePosPwaInstall } from '../lib/usePosPwaInstall';
import { useKeptCatalog, useTillReconnect } from '../lib/useTillReconnect';

const SellPage = lazy(() => import('./SellPage'));

const REFRESH_INTERVAL_MS = 10 * 60 * 1000;
const BOOT_RETRY_MS = 15 * 1000;

/**
 * `/erp/pos/terminal`: the till on a shop's own device, over the whole window
 * and installable as an app. Unpaired, it asks for the one-time code from
 * Device pairing. Paired, it stays locked until somebody signs in with a PIN
 * or badge. Unlocked, it is the Sell screen on this device's register; locking
 * keeps the pairing and the order in hand.
 */
export default function PosTerminalPage() {
  const toast = useToast();
  const online = useOnline();
  const full = useFullScreen();

  const [booting, setBooting] = useState(true);
  const [initialCode, setInitialCode] = useState('');
  useEffect(() => {
    const url = new URL(window.location.href);
    const fragment = new URLSearchParams(url.hash.slice(1));
    const code =
      fragment.get('pair') ?? url.searchParams.get('code') ?? url.searchParams.get('token');
    if (code === null) return;
    setInitialCode(code);
    url.searchParams.delete('token');
    url.searchParams.delete('code');
    if (fragment.has('pair')) {
      fragment.delete('pair');
      url.hash = fragment.toString();
    }
    window.history.replaceState(window.history.state, '', url);
  }, []);
  /** The pairing could not be checked: nothing says this till is unpaired. */
  const [bootError, setBootError] = useState<string | null>(null);
  /** The pairing and staff come from this device: the server has not answered yet. */
  const [fromDevice, setFromDevice] = useState(false);
  const [bootTry, setBootTry] = useState(0);
  const [hostInfo, setHostInfo] = useState<ErpHostContext | null>(null);
  const [terminal, setTerminal] = useState<PairedTerminal | null>(null);
  const [cashiers, setCashiers] = useState<readonly TerminalCashier[]>([]);
  const [quickPinEnabled, setQuickPinEnabled] = useState(false);
  const [clockEnabled, setClockEnabled] = useState(false);
  const [offlineReadyIds, setOfflineReadyIds] = useState<ReadonlySet<string>>(() => new Set());
  const [lastCashierId, setLastCashierId] = useState('');
  const [loadingCashiers, setLoadingCashiers] = useState(false);
  const [rosterError, setRosterError] = useState<string | null>(null);

  const [activeCashier, setActiveCashier] = useState<{
    readonly signIn: CashierSignIn;
    readonly name: string;
  } | null>(null);
  const pwa = usePosPwaInstall(activeCashier !== null);
  /** Held only while the till is unlocked with no connection, to sign in once it is back. */
  const pinRef = useRef('');
  const tokenRef = useRef<string | null>(null);
  const refreshEpochRef = useRef(0);
  const terminalRef = useRef<PairedTerminal | null>(null);
  terminalRef.current = terminal;

  const refreshOfflineReady = useCallback(async (target?: PairedTerminal | null) => {
    const t = target ?? terminalRef.current;
    if (!t) return;
    const known = await offlineCashiers(t).catch(() => []);
    setOfflineReadyIds(new Set(known.map((c) => c.userId)));
    try {
      setLastCashierId(window.localStorage.getItem(`pos:last-cashier:${t.registerId}`) ?? '');
    } catch {
      // Storage unavailable (private mode).
    }
  }, []);

  const loadRoster = useCallback(
    async (paired?: PairedTerminal | null) => {
      const target = paired ?? terminalRef.current;
      setLoadingCashiers(true);
      setRosterError(null);
      try {
        const roster = await fetchTerminalRoster();
        setCashiers(roster.cashiers);
        setQuickPinEnabled(roster.quickPinEnabled);
        setClockEnabled(roster.clockEnabled);
        setFromDevice(false);
        if (target) {
          void keepTill(target, roster.cashiers);
          void refreshOfflineReady(target);
        }
      } catch (err) {
        // Unpaired from the back office while locked or signed in: end the
        // cashier session and clear cached terminal state before returning to pairing.
        if (err instanceof ErpApiError && err.status === 401) {
          tokenRef.current = null;
          pinRef.current = '';
          withdrawTillRequests(runtime);
          clearPosTerminalSession();
          setActiveCashier(null);
          setCashiers([]);
          if (target) void forgetTill(target);
          setTerminal(null);
          return;
        }
        const known = target && isLikelyOfflineError(err) ? await offlineCashiers(target) : [];
        if (known.length > 0) {
          setCashiers(known);
          setOfflineReadyIds(new Set(known.map((c) => c.userId)));
          setFromDevice(true);
        } else setRosterError(errorText(err, 'The server did not answer.'));
      } finally {
        setLoadingCashiers(false);
      }
    },
    [refreshOfflineReady],
  );

  const runtime = useAppRuntime();
  // Cold start: verify existing device cookie and resolve subdomain workspace label.
  const bootQuery = useQuery(
    {
      queryKey: ['erp', 'pos', 'terminal-boot', bootTry],
      queryFn: async () => {
        const hostPromise = fetchErpHostContext().catch(() => null);
        try {
          const verified = await verifyTerminal();
          return {
            hostInfo: await hostPromise,
            verified,
            offlineTill: null as PairedTerminal | null,
            offlineKnown: [] as readonly TerminalCashier[],
            error: null as string | null,
          };
        } catch (err) {
          const till = isLikelyOfflineError(err) ? await lastTill() : null;
          const known = till ? await offlineCashiers(till) : [];
          return {
            hostInfo: await hostPromise,
            verified: null as PairedTerminal | null,
            offlineTill: till && known.length > 0 ? till : null,
            offlineKnown: known,
            error: till && known.length > 0 ? null : errorText(err, 'Could not reach the server.'),
          };
        }
      },
      ...LIVE_QUERY,
    },
    runtime.queryClient,
  );

  useEffect(() => {
    if (!bootQuery.data) return;
    const { hostInfo: info, verified, offlineTill, offlineKnown, error } = bootQuery.data;
    if (info) setHostInfo(info);
    if (verified) {
      setTerminal(verified);
      void loadRoster(verified);
    } else if (offlineTill) {
      setTerminal(offlineTill);
      setCashiers(offlineKnown);
      setFromDevice(true);
    } else if (error) {
      setBootError(error);
    } else {
      setTerminal(null);
      void lastTill().then((till) => till && forgetTill(till));
    }
    if (verified || offlineTill) setInitialCode('');
    setBooting(false);
  }, [bootQuery.data, loadRoster]);

  useEffect(() => () => clearPosTerminalSession(), []);

  const retryBoot = useCallback(() => {
    setBooting(true);
    setBootError(null);
    setBootTry((n) => n + 1);
  }, []);
  useEffect(() => {
    if (!bootError) return;
    const id = window.setInterval(retryBoot, BOOT_RETRY_MS);
    window.addEventListener('online', retryBoot);
    return () => {
      window.clearInterval(id);
      window.removeEventListener('online', retryBoot);
    };
  }, [bootError, retryBoot]);

  // Keep the cashier's till session token fresh while unlocked.
  useEffect(() => {
    if (!activeCashier) return;
    tokenRef.current = activeCashier.signIn.sessionToken;
    const epoch = (refreshEpochRef.current += 1);
    let asking = false;
    const refresh = () => {
      const current = tokenRef.current;
      if (refreshEpochRef.current !== epoch || !current || asking) return;
      asking = true;
      void refreshCashierSession(current).then(
        (next) => {
          asking = false;
          if (refreshEpochRef.current !== epoch || tokenRef.current !== current) return;
          tokenRef.current = next.sessionToken;
          updatePosTerminalBearerToken(next.sessionToken);
        },
        (err: unknown) => {
          asking = false;
          if (refreshEpochRef.current !== epoch || tokenRef.current !== current) return;
          // Only the server can end the sign-in: through an outage the till keeps selling.
          if (!(err instanceof ErpApiError) || (err.status !== 401 && err.status !== 403)) return;
          tokenRef.current = null;
          clearPosTerminalSession();
          setActiveCashier(null);
          void loadRoster();
          toast.push('Your sign-in ended. Enter your PIN to carry on.', 'info');
        },
      );
    };
    const id = window.setInterval(refresh, REFRESH_INTERVAL_MS);
    window.addEventListener('online', refresh);
    // A refused request may mean somebody took this person off the till meanwhile.
    const stopWatching = subscribeSessionUnauthorized(refresh);
    return () => {
      refreshEpochRef.current += 1;
      window.clearInterval(id);
      window.removeEventListener('online', refresh);
      stopWatching();
    };
  }, [activeCashier, loadRoster, toast]);

  const registerId = terminal?.registerId ?? '';
  const unlocked = activeCashier !== null;
  const idleMinutesQuery = useQuery(
    {
      queryKey: ['erp', 'pos', 'idle-minutes', registerId],
      queryFn: ({ signal }) => fetchIdleMinutes(registerId, signal),
      enabled: unlocked && Boolean(registerId),
      ...LIVE_QUERY,
    },
    runtime.queryClient,
  );
  const idleMinutes = unlocked && registerId ? (idleMinutesQuery.data ?? 0) : 0;

  const handleInstall = async () => {
    const outcome = await pwa.install();
    if (outcome === 'accepted') {
      toast.push('The till is installed on this device.', 'success');
    } else if (outcome === 'manual') {
      toast.push('Use your browser menu: "Install app" or "Add to Home Screen".', 'info');
    }
  };

  const paired = (next: PairedTerminal) => {
    setInitialCode('');
    setTerminal(next);
    toast.push(`Paired with ${next.registerName || 'the register'}.`, 'success');
    void loadRoster(next);
  };

  const signedIn = (signIn: CashierSignIn, name: string, pin: string) => {
    if (!terminal) return;
    const cashier = cashiers.find((c) => c.userId === signIn.userId);
    if (signIn.sessionToken && cashier) void tillSignedIn(terminal, signIn, cashier, pin);
    if (signIn.userId) {
      setLastCashierId(signIn.userId);
      try {
        window.localStorage.setItem(`pos:last-cashier:${terminal.registerId}`, signIn.userId);
      } catch {
        // Storage unavailable.
      }
    }
    pinRef.current = signIn.sessionToken ? '' : pin;
    connectPosTerminalSession(
      { tenantId: terminal.tenantId, companyId: signIn.companyId || terminal.companyId },
      signIn.sessionToken,
      signIn.userId || signIn.employeeId,
    );
    invalidateErpResources('entity:', 'pos:');
    setActiveCashier({ signIn, name });
  };

  const lock = async () => {
    const token = tokenRef.current ?? activeCashier?.signIn.sessionToken;
    tokenRef.current = null;
    pinRef.current = '';
    withdrawTillRequests(runtime);
    clearPosTerminalSession();
    setActiveCashier(null);
    if (token) {
      await cashierLogout(token).catch(() => undefined);
    }
    void loadRoster();
  };

  const awaiting = unlocked && activeCashier.signIn.sessionToken === '';
  useTillReconnect({
    awaiting,
    waitingLocked: fromDevice && !unlocked,
    signIn: () => ({ pin: pinRef.current, userId: activeCashier?.signIn.userId }),
    onSignedIn: (next) => {
      pinRef.current = '';
      tokenRef.current = next.sessionToken;
      updatePosTerminalBearerToken(next.sessionToken);
      setActiveCashier((now) => now && { ...now, signIn: next });
      invalidateErpResources('entity:', 'pos:', 'bootstrap:');
      void loadRoster();
    },
    onRefused: () => {
      void lock();
      toast.push('The connection is back. Enter your PIN again to send the offline sales.', 'warn');
    },
    onServerBack: () => void loadRoster(),
  });
  useKeptCatalog(unlocked && !awaiting);

  useIdleLock(unlocked ? idleMinutes : 0, () => {
    void lock();
    toast.push('The till locked itself because nobody was using it.', 'info');
  });

  const register = terminal?.registerName || '';
  const bar = (
    <>
      <StoreIcon className="size-5 shrink-0 text-[var(--eh-ink)]" aria-hidden="true" />
      <span className="min-w-0 truncate text-base font-semibold text-ink">
        {register || hostInfo?.tenantName || 'Till'}
      </span>
      {(!online || fromDevice || awaiting) && (
        <Chip tone="warn" icon={null}>
          <span className="inline-flex items-center gap-1">
            <WifiOffIcon className="size-3" aria-hidden="true" /> Offline
          </span>
        </Chip>
      )}
      <span className="flex-1" />
      {!pwa.installed && (
        <Btn
          variant="quiet"
          className="min-h-10 pointer-coarse:min-h-11"
          icon={<DownloadIcon className="size-4" />}
          onClick={() => void handleInstall()}
        >
          Install as an app
        </Btn>
      )}
      {full.supported && !pwa.installed && (
        <Btn
          variant="quiet"
          className="min-h-10 pointer-coarse:min-h-11"
          icon={
            full.active ? (
              <Minimize2Icon className="size-4" />
            ) : (
              <Maximize2Icon className="size-4" />
            )
          }
          onClick={full.toggle}
        >
          <span className="max-sm:sr-only">
            {full.active ? 'Leave full screen' : 'Full screen'}
          </span>
        </Btn>
      )}
      {activeCashier && (
        <>
          <bdi className={cn(chromeText.sm, 'max-w-40 truncate text-ink2')}>
            {activeCashier.name}
          </bdi>
          <Btn
            variant="ghost"
            className="min-h-10 pointer-coarse:min-h-11"
            icon={<LockIcon className="size-4" />}
            onClick={() => void lock()}
          >
            Lock
          </Btn>
        </>
      )}
    </>
  );

  return (
    <KioskFrame title={register ? `Till · ${register}` : 'Till'} bar={bar}>
      {booting ? (
        <p role="status" className="m-auto p-8 text-sm text-ink3">
          Checking this device…
        </p>
      ) : bootError ? (
        <section role="alert" className="m-auto w-full max-w-md space-y-4 p-6">
          <h1 className="text-xl font-semibold text-ink">This till cannot reach the server</h1>
          <p className="text-sm text-ink3">
            Check that the shop server is running and this device is on the network. The till tries
            again every few seconds and keeps its pairing. Somebody who has unlocked it in the last
            3 days can also open it without a connection. ({bootError})
          </p>
          <Btn
            variant="primary"
            className="min-h-12 w-full"
            icon={<RefreshCwIcon className="size-4" />}
            onClick={retryBoot}
          >
            Try again
          </Btn>
        </section>
      ) : !terminal ? (
        <TerminalPairing initialCode={initialCode} onPaired={paired} />
      ) : !activeCashier ? (
        <TerminalLock
          register={register || 'This register'}
          registerId={terminal.registerId}
          cashiers={cashiers}
          loading={loadingCashiers}
          problem={rosterError}
          onRefresh={() => void loadRoster()}
          onSignedIn={signedIn}
          offlineUnlock={(input) => unlockOffline(terminal, input)}
          quickPinEnabled={quickPinEnabled}
          clockEnabled={clockEnabled}
          offline={!online || fromDevice}
          offlineReadyIds={offlineReadyIds}
          lastCashierId={lastCashierId}
        />
      ) : (
        <Suspense
          fallback={
            <p role="status" className="m-auto p-8 text-sm text-ink3">
              Opening the till…
            </p>
          }
        >
          <TerminalPerson value={activeCashier.signIn.employeeId}>
            <SellPage
              terminalRegisterId={terminal.registerId}
              station={{
                cashier: activeCashier.name,
                onLock: () => void lock(),
                onInstall: pwa.installed ? undefined : () => void handleInstall(),
              }}
            />
          </TerminalPerson>
        </Suspense>
      )}
    </KioskFrame>
  );
}
