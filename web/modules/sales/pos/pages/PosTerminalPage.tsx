import { lazy, Suspense, useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import {
  CheckCircle2,
  Download,
  KeyRound,
  Link2,
  Lock,
  MonitorSmartphone,
  RefreshCw,
  UserRound,
  Wifi,
  WifiOff,
} from 'lucide-react';
import { Btn, Chip, chromeText, cn, Field, Notice, TextInput, useToast } from '@linearbits/sdk/ui';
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
import { errorText } from '../lib/errors';
import {
  cashierLogout,
  cashierPinLogin,
  claimPairingCode,
  fetchTerminalCashiers,
  refreshCashierSession,
  verifyTerminal,
  type CashierSignIn,
  type PairedTerminal,
  type TerminalCashier,
} from '../lib/terminalAuth';
import { usePosPwaInstall } from '../lib/usePosPwaInstall';

const SellPage = lazy(() => import('./SellPage'));

const KEYPAD_DIGITS = ['1', '2', '3', '4', '5', '6', '7', '8', '9', 'Clear', '0', '⌫'] as const;
const REFRESH_INTERVAL_MS = 10 * 60 * 1000;
const BOOT_RETRY_MS = 15 * 1000;

/**
 * `/erp/pos/terminal`: installable shop POS terminal (standalone PWA).
 *
 * 1. Unpaired device -> enter a 1-time pairing code generated in ERP → POS → Devices.
 * 2. Paired device   -> locked cashier PIN / badge screen (lists cashiers allowed at this location).
 * 3. Active cashier  -> full POS checkout (`SellPage`) bound to this terminal's register, with
 *    instant "Lock / Switch cashier" that keeps the terminal paired across shifts and staff changes.
 */
export default function PosTerminalPage() {
  const toast = useToast();
  const online = useOnline();
  const pwa = usePosPwaInstall();

  const [booting, setBooting] = useState(true);
  /** The pairing could not be checked: nothing says this till is unpaired. */
  const [bootError, setBootError] = useState<string | null>(null);
  const [bootTry, setBootTry] = useState(0);
  const [hostInfo, setHostInfo] = useState<ErpHostContext | null>(null);
  const [terminal, setTerminal] = useState<PairedTerminal | null>(null);
  const [cashiers, setCashiers] = useState<readonly TerminalCashier[]>([]);
  const [loadingCashiers, setLoadingCashiers] = useState(false);

  // Pairing form
  const [pairingCode, setPairingCode] = useState(() => {
    if (typeof window === 'undefined') return '';
    const params = new URLSearchParams(window.location.search);
    return params.get('code') ?? params.get('token') ?? '';
  });
  const [pairingBusy, setPairingBusy] = useState(false);
  const [pairingError, setPairingError] = useState<string | null>(null);

  // Cashier PIN lock screen
  const [selectedUserId, setSelectedUserId] = useState('');
  const [badgeId, setBadgeId] = useState('');
  const [pin, setPin] = useState('');
  const [loginBusy, setLoginBusy] = useState(false);
  const [loginError, setLoginError] = useState<string | null>(null);

  // Signed-in cashier
  const [activeCashier, setActiveCashier] = useState<{
    readonly signIn: CashierSignIn;
    readonly name: string;
  } | null>(null);
  const tokenRef = useRef<string | null>(null);

  const loadRoster = useCallback(async () => {
    setLoadingCashiers(true);
    try {
      const list = await fetchTerminalCashiers();
      setCashiers(list);
      setSelectedUserId((cur) => {
        if (cur && list.some((c) => c.userId === cur)) return cur;
        return list[0]?.userId ?? '';
      });
    } catch (err) {
      toast.push(errorText(err, 'Could not load cashiers for this terminal.'), 'error');
    } finally {
      setLoadingCashiers(false);
    }
  }, [toast]);

  // Cold start: verify existing device cookie and resolve subdomain workspace label.
  useEffect(() => {
    let active = true;
    void fetchErpHostContext().then(
      (info) => {
        if (active) setHostInfo(info);
      },
      () => undefined,
    );
    void verifyTerminal()
      .then((verified) => {
        if (!active) return;
        setTerminal(verified);
        if (verified) void loadRoster();
      })
      .catch((err) => {
        if (active) setBootError(errorText(err, 'Could not reach the server.'));
      })
      .finally(() => {
        if (active) setBooting(false);
      });
    return () => {
      active = false;
      clearPosTerminalSession();
    };
  }, [loadRoster, bootTry]);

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
    const refresh = () => {
      const current = tokenRef.current;
      if (!current) return;
      void refreshCashierSession(current).then(
        (next) => {
          tokenRef.current = next.sessionToken;
          updatePosTerminalBearerToken(next.sessionToken);
        },
        (err: unknown) => {
          // Only the server can end the sign-in: through an outage the till keeps selling.
          if (!(err instanceof ErpApiError) || (err.status !== 401 && err.status !== 403)) return;
          tokenRef.current = null;
          clearPosTerminalSession();
          setActiveCashier(null);
          toast.push('Cashier session expired — enter your PIN to resume.', 'info');
        },
      );
    };
    const id = window.setInterval(refresh, REFRESH_INTERVAL_MS);
    window.addEventListener('online', refresh);
    return () => {
      window.clearInterval(id);
      window.removeEventListener('online', refresh);
    };
  }, [activeCashier, toast]);

  const handleInstall = async () => {
    const outcome = await pwa.install();
    if (outcome === 'accepted') {
      toast.push('Linear POS installed on this device.', 'success');
    } else if (outcome === 'manual') {
      toast.push(
        'Use your browser menu ("Install app" or "Add to Home Screen") to install Linear POS on this shop device.',
        'info',
      );
    }
  };

  const handleClaim = async (e: FormEvent) => {
    e.preventDefault();
    if (pairingBusy || !pairingCode.trim()) return;
    setPairingBusy(true);
    setPairingError(null);
    try {
      const paired = await claimPairingCode(pairingCode);
      setTerminal(paired);
      setPairingCode('');
      toast.push(`Terminal registered to ${paired.registerName || 'POS register'}.`, 'success');
      await loadRoster();
    } catch (err) {
      setPairingError(errorText(err, 'Invalid or expired pairing code.'));
    } finally {
      setPairingBusy(false);
    }
  };

  const handleCashierSignIn = async (e?: FormEvent) => {
    e?.preventDefault();
    if (!terminal || loginBusy || !pin.trim()) return;
    setLoginBusy(true);
    setLoginError(null);
    try {
      const signIn = await cashierPinLogin({
        pin,
        ...(badgeId.trim() ? { badgeId: badgeId.trim() } : { userId: selectedUserId }),
      });
      const matched = cashiers.find((c) => c.userId === signIn.userId);
      const name = matched?.fullName ?? 'Cashier';
      connectPosTerminalSession(
        { tenantId: terminal.tenantId, companyId: signIn.companyId || terminal.companyId },
        signIn.sessionToken,
      );
      invalidateErpResources('entity:', 'pos:');
      setActiveCashier({ signIn, name });
      setPin('');
      setBadgeId('');
    } catch (err) {
      setLoginError(errorText(err, 'Could not sign in with that PIN.'));
      setPin('');
    } finally {
      setLoginBusy(false);
    }
  };

  const handleSwitchCashier = async () => {
    const token = tokenRef.current ?? activeCashier?.signIn.sessionToken;
    tokenRef.current = null;
    withdrawTillRequests();
    clearPosTerminalSession();
    setActiveCashier(null);
    setPin('');
    setLoginError(null);
    if (token) {
      await cashierLogout(token).catch(() => undefined);
    }
    void loadRoster();
  };

  const handleKeypad = (key: (typeof KEYPAD_DIGITS)[number]) => {
    setLoginError(null);
    if (key === 'Clear') {
      setPin('');
    } else if (key === '⌫') {
      setPin((prev) => prev.slice(0, -1));
    } else if (pin.length < 8) {
      setPin((prev) => prev + key);
    }
  };

  const headerTitle = terminal?.registerName || hostInfo?.tenantName || 'Linear POS Terminal';

  return (
    <div className="flex min-h-screen flex-col bg-canvas text-ink">
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-edge bg-panel px-4 py-2.5">
        <div className="flex items-center gap-2.5">
          <MonitorSmartphone className="size-4 text-accent" aria-hidden="true" />
          <span className={cn(chromeText.sm, 'font-semibold text-ink')}>{headerTitle}</span>
          {hostInfo?.matched && hostInfo.host && (
            <Chip tone="default" icon={null}>
              {hostInfo.host}
            </Chip>
          )}
          <Chip tone={online ? 'good' : 'warn'} icon={null}>
            {online ? (
              <span className="inline-flex items-center gap-1">
                <Wifi className="size-3" /> Online
              </span>
            ) : (
              <span className="inline-flex items-center gap-1">
                <WifiOff className="size-3" /> Offline queue active
              </span>
            )}
          </Chip>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {!pwa.installed && (
            <Btn
              size="xs"
              variant={pwa.canPromptInstall ? 'primary' : 'quiet'}
              icon={<Download className="size-3" />}
              onClick={() => void handleInstall()}
            >
              Install POS
            </Btn>
          )}
          {activeCashier && (
            <>
              <Chip tone="good" icon={null}>
                {`${activeCashier.name} · ${activeCashier.signIn.roleTier}`}
              </Chip>
              <Btn
                size="xs"
                variant="quiet"
                icon={<Lock className="size-3" />}
                onClick={() => void handleSwitchCashier()}
              >
                Lock / Switch cashier
              </Btn>
            </>
          )}
        </div>
      </header>

      {booting ? (
        <main className="flex flex-1 items-center justify-center p-8">
          <p role="status" className="text-sm text-ink3">
            Checking terminal registration…
          </p>
        </main>
      ) : bootError ? (
        <main className="flex flex-1 items-center justify-center p-6">
          <section
            role="alert"
            className="w-full max-w-md space-y-4 rounded-[var(--radius)] border border-edge bg-panel p-6"
          >
            <h1 className="text-lg font-semibold text-ink">This till cannot reach the server</h1>
            <p className={cn(chromeText.sm, 'text-ink3')}>
              Check that the shop server is running and this device is on the network. The till
              tries again every few seconds and keeps its pairing. ({bootError})
            </p>
            <Btn
              variant="primary"
              className="w-full"
              icon={<RefreshCw className="size-4" />}
              onClick={retryBoot}
            >
              Try again
            </Btn>
          </section>
        </main>
      ) : !terminal ? (
        <main className="flex flex-1 items-center justify-center p-6">
          <section className="w-full max-w-md space-y-5 rounded-[var(--radius)] border border-edge bg-panel p-6 shadow-sm">
            <header className="space-y-1">
              <div className="flex items-center gap-2 text-accent">
                <Link2 className="size-5" aria-hidden="true" />
                <span className={cn(chromeText.xs, 'font-semibold uppercase tracking-wide')}>
                  Shop terminal setup
                </span>
              </div>
              <h1 className="text-lg font-semibold text-ink">Register this POS terminal</h1>
              <p className={cn(chromeText.sm, 'text-ink3')}>
                In your ERP back office, open <strong>Point of sale → Device pairing</strong>,
                generate a one-time pairing code for this shop register, and enter it below.
              </p>
            </header>

            <form onSubmit={(e) => void handleClaim(e)} className="space-y-4">
              <Field
                label="Pairing code"
                hint="8-digit numeric code or scanned pairing token."
                error={pairingError ?? undefined}
                required
              >
                <TextInput
                  id="pos-pairing-code"
                  name="pairing_code"
                  value={pairingCode}
                  onChange={(e) => {
                    setPairingCode(e.target.value);
                    setPairingError(null);
                  }}
                  placeholder="1234 5678"
                  className="font-mono text-base tracking-widest"
                  autoComplete="off"
                  autoFocus
                  required
                />
              </Field>
              <Btn
                type="submit"
                variant="primary"
                className="w-full"
                loading={pairingBusy}
                disabled={pairingBusy || !pairingCode.trim()}
                icon={<CheckCircle2 className="size-4" />}
              >
                {pairingBusy ? 'Registering terminal…' : 'Register POS terminal'}
              </Btn>
            </form>
          </section>
        </main>
      ) : !activeCashier ? (
        <main className="flex flex-1 items-center justify-center p-6">
          <section className="grid w-full max-w-3xl gap-6 rounded-[var(--radius)] border border-edge bg-panel p-6 shadow-sm md:grid-cols-2">
            <div className="space-y-4">
              <div className="flex items-center justify-between gap-2">
                <div>
                  <p className={cn(chromeText.xs, 'font-semibold uppercase text-accent')}>
                    Cashier sign-in
                  </p>
                  <h1 className="text-lg font-semibold text-ink">
                    {terminal.registerName || 'Paired POS Register'}
                  </h1>
                </div>
                <Btn
                  size="xs"
                  variant="quiet"
                  icon={<RefreshCw className="size-3" />}
                  loading={loadingCashiers}
                  onClick={() => void loadRoster()}
                >
                  Refresh
                </Btn>
              </div>

              {cashiers.length === 0 ? (
                <Notice
                  badge="No cashiers"
                  badgeTone="warning"
                  title="No PIN-enrolled cashiers for this location"
                  description="Add POS staff with a PIN in ERP → Point of sale → Device pairing, or scan a badge ID below."
                />
              ) : (
                <div className="grid gap-2" role="radiogroup" aria-label="Select cashier">
                  {cashiers.map((c) => {
                    const selected = !badgeId.trim() && selectedUserId === c.userId;
                    return (
                      <button
                        key={c.userId}
                        type="button"
                        role="radio"
                        aria-checked={selected}
                        onClick={() => {
                          setSelectedUserId(c.userId);
                          setBadgeId('');
                          setLoginError(null);
                        }}
                        className={cn(
                          'flex items-center justify-between rounded-[var(--radius)] border px-3 py-2.5 text-left transition',
                          selected
                            ? 'border-accent bg-accent/10 text-ink'
                            : 'border-edge bg-panel2 text-ink2 hover:border-border-control-hover',
                        )}
                      >
                        <span className="flex items-center gap-2 font-medium">
                          <UserRound className="size-4 shrink-0" aria-hidden="true" />
                          {c.fullName}
                        </span>
                        <Chip tone={selected ? 'good' : 'default'} icon={null}>
                          {c.roleTier}
                        </Chip>
                      </button>
                    );
                  })}
                </div>
              )}

              <Field label="Or scan employee badge" dense>
                <TextInput
                  value={badgeId}
                  onChange={(e) => {
                    setBadgeId(e.target.value);
                    setLoginError(null);
                  }}
                  placeholder="Badge ID"
                  autoComplete="off"
                />
              </Field>
            </div>

            <form
              onSubmit={(e) => void handleCashierSignIn(e)}
              className="flex flex-col justify-between space-y-4 rounded-[var(--radius)] border border-edge bg-panel2 p-4"
            >
              <div className="space-y-3">
                <Field label="Enter PIN" error={loginError ?? undefined}>
                  <TextInput
                    type="password"
                    inputMode="numeric"
                    value={pin}
                    onChange={(e) => {
                      setPin(e.target.value.replace(/\D/g, '').slice(0, 8));
                      setLoginError(null);
                    }}
                    placeholder="••••"
                    className="text-center font-mono text-xl tracking-[0.4em]"
                    autoComplete="off"
                  />
                </Field>

                <div className="grid grid-cols-3 gap-2">
                  {KEYPAD_DIGITS.map((digit) => (
                    <button
                      key={digit}
                      type="button"
                      onClick={() => handleKeypad(digit)}
                      className="rounded-[var(--radius)] border border-edge bg-panel py-3 text-base font-semibold text-ink hover:bg-surface-200 active:scale-[0.98]"
                    >
                      {digit}
                    </button>
                  ))}
                </div>
              </div>

              <Btn
                type="submit"
                variant="primary"
                className="w-full"
                loading={loginBusy}
                disabled={loginBusy || !pin.trim() || (!selectedUserId && !badgeId.trim())}
                icon={<KeyRound className="size-4" />}
              >
                {loginBusy ? 'Signing in…' : 'Unlock till'}
              </Btn>
            </form>
          </section>
        </main>
      ) : (
        <main className="flex-1 overflow-y-auto">
          <Suspense
            fallback={
              <div className="flex flex-1 items-center justify-center p-8 text-sm text-ink3">
                Loading POS till…
              </div>
            }
          >
            <SellPage
              terminalRegisterId={terminal.registerId}
              station={{
                cashier: activeCashier.name,
                onLock: () => void handleSwitchCashier(),
                onInstall: pwa.installed ? undefined : () => void handleInstall(),
              }}
            />
          </Suspense>
        </main>
      )}
    </div>
  );
}
