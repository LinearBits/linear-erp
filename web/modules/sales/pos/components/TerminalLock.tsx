import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  CameraIcon,
  IdCardIcon,
  KeyRoundIcon,
  NfcIcon,
  RefreshCwIcon,
  SearchIcon,
  UsersIcon,
  WifiOffIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Field, focusRing, TextInput } from '@linearbits/sdk/ui';
import { ErpApiError } from '@erp-platform/api/http';
import { LoadFailed, Monogram } from '@erp/components/CommerceBlocks';
import { errorText } from '../lib/errors';
import { isLikelyOfflineError } from '../lib/offlineQueue';
import { isWebNfcSupported, parseBadgeScan, readNfcTagOnce } from '../lib/posScanInput';
import { createWedgeDetector } from '../lib/scanner';
import {
  cashierPinLogin,
  clockAtTill,
  type CashierSignIn,
  type ClockAction,
  type TerminalCashier,
} from '../lib/terminalAuth';
import { terminalRoleName } from '../lib/tillStaff';
import { isCameraScannerSupported, QrCodeScannerSheet } from './QrCodeScannerSheet';
import { clockedText, TerminalClock } from './TerminalClock';
import { PIN_MIN, TerminalLockStatusBar, TerminalPinPad } from './TerminalLockParts';

type UnlockMode = 'staff' | 'quick-pin' | 'badge';
type RoleFilter = 'all' | 'managers' | 'cashiers';

/** Why the till stayed locked, in words that say what to do next. */
export function signInProblem(err: unknown, quickPin = false): string {
  const said = errorText(err, '').toLowerCase();
  // The time clock says it itself ("You are already clocked in.").
  if (said.includes('clock')) return errorText(err, '');
  if (said.includes('locked'))
    return quickPin
      ? 'Too many wrong PINs for Quick PIN. Pick your name instead, or try again later.'
      : 'Too many wrong PINs. Wait a few minutes, then try again.';
  if (said.includes('not enrolled')) return 'No PIN is set for this person. Ask a manager for one.';
  if (said.includes('badge')) return 'That badge is not known here. Pick your name instead.';
  if (said.includes('not assigned')) return 'This person does not work at this register.';
  if (err instanceof ErpApiError && err.status === 401)
    return 'That PIN is not right. Check it and try again.';
  return errorText(err, 'The till could not sign you in.');
}

function isManagerTier(c: TerminalCashier): boolean {
  return c.roleTier === 'supervisor' || c.roleTier === 'pos_admin';
}

/**
 * Multi-method locked till screen (Supabase-Studio monochrome density):
 * 1. Staff roster + PIN (with search, role filter, last cashier, offline dot)
 * 2. Fast Quick PIN-only sign-in (when server fingerprint key or offline cache is ready)
 * 3. Badge / QR card / NFC card + PIN (wedge scanner, camera QR, Web NFC, manual entry)
 */
export function TerminalLock({
  register,
  registerId,
  cashiers,
  loading,
  problem,
  onRefresh,
  onSignedIn,
  offlineUnlock,
  quickPinEnabled = false,
  clockEnabled = false,
  offline = false,
  offlineReadyIds,
  lastCashierId,
}: {
  readonly register: string;
  readonly registerId?: string | undefined;
  readonly cashiers: readonly TerminalCashier[];
  readonly loading: boolean;
  readonly problem: string | null;
  readonly onRefresh: () => void;
  readonly onSignedIn: (signIn: CashierSignIn, name: string, pin: string) => void;
  readonly offlineUnlock?:
    | ((input: {
        readonly pin: string;
        readonly userId?: string | undefined;
        readonly badgeId?: string | undefined;
      }) => Promise<CashierSignIn>)
    | undefined;
  readonly quickPinEnabled?: boolean | undefined;
  /** Staff clock in and out here too, without unlocking the till. */
  readonly clockEnabled?: boolean | undefined;
  readonly offline?: boolean | undefined;
  readonly offlineReadyIds?: ReadonlySet<string> | undefined;
  readonly lastCashierId?: string | undefined;
}) {
  const [mode, setMode] = useState<UnlockMode>('staff');
  const [picked, setPicked] = useState('');
  const [search, setSearch] = useState('');
  const [roleFilter, setRoleFilter] = useState<RoleFilter>('all');
  const [badge, setBadge] = useState('');
  const [typingBadge, setTypingBadge] = useState(false);
  const [pin, setPin] = useState('');
  const [showPin, setShowPin] = useState(false);
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<string | null>(null);
  const [clocked, setClocked] = useState<string | null>(null);
  const [scanningQr, setScanningQr] = useState(false);
  const [listeningNfc, setListeningNfc] = useState(false);
  const pinRef = useRef<HTMLInputElement>(null);
  const nfcAbortRef = useRef<AbortController | null>(null);
  const cameraReady = isCameraScannerSupported();
  const nfcReady = isWebNfcSupported();
  const allowQuickPin = quickPinEnabled || (offline && Boolean(offlineUnlock));

  useEffect(() => () => nfcAbortRef.current?.abort(), []);

  const badgeOwner = useMemo(
    () => (badge ? cashiers.find((c) => c.badgeIds.includes(badge)) : undefined),
    [badge, cashiers],
  );
  const person =
    badgeOwner ??
    (badge
      ? undefined
      : (cashiers.find((c) => c.userId === picked) ??
        (cashiers.length === 1 ? cashiers[0] : undefined)));

  const filteredCashiers = useMemo(() => {
    const q = search.trim().toLowerCase();
    return [...cashiers]
      .filter((c) => {
        if (roleFilter === 'managers' && !isManagerTier(c)) return false;
        if (roleFilter === 'cashiers' && isManagerTier(c)) return false;
        if (!q) return true;
        return (
          c.fullName.toLowerCase().includes(q) ||
          terminalRoleName(c).toLowerCase().includes(q) ||
          c.badgeIds.some((b) => b.toLowerCase().includes(q))
        );
      })
      .sort((a, b) => {
        if (lastCashierId && a.userId === lastCashierId) return -1;
        if (lastCashierId && b.userId === lastCashierId) return 1;
        return 0;
      });
  }, [cashiers, search, roleFilter, lastCashierId]);

  const known = mode === 'quick-pin' ? allowQuickPin : Boolean(person) || badge.trim() !== '';

  const choose = (userId: string) => {
    setMode('staff');
    setPicked(userId);
    setBadge('');
    setTypingBadge(false);
    setPin('');
    setRefused(null);
    pinRef.current?.focus();
  };

  const applyBadge = useCallback((raw: string) => {
    const parsed = parseBadgeScan(raw);
    if (!parsed) return;
    setBadge(parsed);
    setPicked('');
    setPin('');
    setRefused(null);
    pinRef.current?.focus();
  }, []);

  // A badge/QR reader types like a barcode scanner; its Enter must not submit the PIN box.
  useEffect(() => {
    const wedge = createWedgeDetector();
    const onKey = (e: KeyboardEvent) => {
      const code = wedge.feed(e.key, e.timeStamp);
      if (code === null) return;
      e.preventDefault();
      e.stopPropagation();
      applyBadge(code);
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [applyBadge]);

  const handleNfcTap = async () => {
    if (listeningNfc) {
      nfcAbortRef.current?.abort();
      setListeningNfc(false);
      return;
    }
    const ctrl = new AbortController();
    nfcAbortRef.current = ctrl;
    setListeningNfc(true);
    setRefused(null);
    try {
      const payload = await readNfcTagOnce(ctrl.signal);
      setMode('badge');
      setTypingBadge(true);
      applyBadge(payload);
    } catch (err) {
      if (!ctrl.signal.aborted) setRefused(errorText(err, 'Could not read that NFC card.'));
    } finally {
      setListeningNfc(false);
    }
  };

  const ready = !busy && known && pin.length >= PIN_MIN;
  const input =
    mode === 'quick-pin'
      ? { pin }
      : badge.trim()
        ? { pin, badgeId: badge.trim() }
        : { pin, userId: person?.userId };
  const nameOf = (userId: string) =>
    cashiers.find((c) => c.userId === userId)?.fullName ?? person?.fullName ?? 'Cashier';

  const clock = async (action: ClockAction) => {
    if (!ready) return;
    setBusy(true);
    setRefused(null);
    setClocked(null);
    try {
      const done = await clockAtTill(action, input);
      setClocked(clockedText(nameOf(done.userId), action, done));
      setPicked('');
      setBadge('');
    } catch (err) {
      setRefused(
        isLikelyOfflineError(err)
          ? 'The server did not answer. Try again when the connection is back: the same clock is never recorded twice.'
          : signInProblem(err, mode === 'quick-pin'),
      );
    } finally {
      setPin('');
      setBusy(false);
      pinRef.current?.focus();
    }
  };

  const signIn = async (e: FormEvent) => {
    e.preventDefault();
    if (!ready) return;
    setBusy(true);
    setRefused(null);
    try {
      const result = await cashierPinLogin(input).catch((err: unknown) => {
        if (offlineUnlock && isLikelyOfflineError(err)) return offlineUnlock(input);
        throw err;
      });
      onSignedIn(result, nameOf(result.userId), pin);
    } catch (err) {
      setRefused(signInProblem(err, mode === 'quick-pin'));
      setPin('');
      setBusy(false);
      pinRef.current?.focus();
    }
  };

  const managerCount = cashiers.filter(isManagerTier).length;
  const tabCls = (active: boolean) =>
    cn(
      focusRing,
      chromeText.xs,
      'inline-flex h-7 items-center gap-1.5 rounded-[calc(var(--radius)-2px)] px-2.5 font-medium',
      active ? 'bg-surface-200 text-ink shadow-xs' : 'text-ink3 hover:text-ink',
    );

  return (
    <div className="m-auto flex w-full max-w-5xl flex-col gap-4 p-4 sm:p-6">
      <div className="grid gap-6 md:grid-cols-[minmax(0,1fr)_20rem]">
        <section aria-label="Staff" className="min-w-0 space-y-3">
          <header className="flex flex-wrap items-start justify-between gap-2">
            <div className="min-w-0">
              <div className="flex items-center gap-2">
                <h1 className="text-xl font-semibold tracking-tight text-ink">Who is selling?</h1>
                {offline && (
                  <span className="inline-flex items-center gap-1 rounded border border-warn/40 bg-warnbg px-1.5 py-0.5 font-mono text-[0.625rem] text-warn uppercase">
                    <WifiOffIcon aria-hidden="true" className="size-3" />
                    Offline
                  </span>
                )}
              </div>
              <p className={cn(chromeText.xs, 'text-ink3')}>{register}</p>
            </div>
            <Btn
              variant="quiet"
              size="sm"
              className="min-h-8 pointer-coarse:min-h-11"
              icon={<RefreshCwIcon className="size-3.5" />}
              loading={loading}
              onClick={onRefresh}
            >
              Refresh
            </Btn>
          </header>

          <div
            role="tablist"
            aria-label="Sign-in method"
            className="inline-flex flex-wrap gap-1 rounded-[var(--radius)] border border-border-default bg-surface-75 p-0.5"
          >
            <button
              tabIndex={0}
              type="button"
              role="tab"
              aria-selected={mode === 'staff'}
              onClick={() => {
                setMode('staff');
                setRefused(null);
              }}
              className={tabCls(mode === 'staff')}
            >
              <UsersIcon aria-hidden="true" className="size-3.5" />
              Staff + PIN
            </button>
            {allowQuickPin && (
              <button
                tabIndex={0}
                type="button"
                role="tab"
                aria-selected={mode === 'quick-pin'}
                onClick={() => {
                  setMode('quick-pin');
                  setBadge('');
                  setPin('');
                  setRefused(null);
                  pinRef.current?.focus();
                }}
                className={tabCls(mode === 'quick-pin')}
              >
                <KeyRoundIcon aria-hidden="true" className="size-3.5" />
                Quick PIN
              </button>
            )}
            <button
              tabIndex={0}
              type="button"
              role="tab"
              aria-selected={mode === 'badge'}
              onClick={() => {
                setMode('badge');
                setTypingBadge(true);
                setRefused(null);
              }}
              className={tabCls(mode === 'badge')}
            >
              <IdCardIcon aria-hidden="true" className="size-3.5" />
              Badge / QR / NFC
            </button>
          </div>

          {mode === 'quick-pin' && (
            <div className="rounded-[var(--radius)] border border-border-default bg-surface-100 p-4 text-sm text-ink2">
              <p className="font-medium text-ink">Enter your unique PIN on the keypad</p>
              <p className={cn(chromeText.xs, 'mt-1 text-ink3')}>
                Fast shift switch — no need to pick your name first. Too many wrong PINs turn Quick
                PIN off for a while; you can still pick your name.
              </p>
            </div>
          )}

          {mode !== 'quick-pin' && cashiers.length > 3 && (
            <div className="flex flex-wrap items-center gap-2">
              <div className="relative min-w-40 flex-1">
                <SearchIcon
                  aria-hidden="true"
                  className="pointer-events-none absolute start-2.5 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
                />
                <TextInput
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="Find cashier or role…"
                  aria-label="Filter staff"
                  className="h-8 ps-8 text-xs"
                />
              </div>
              {managerCount > 0 && (
                <div className="inline-flex gap-1" role="group" aria-label="Filter by role">
                  {(['all', 'managers', 'cashiers'] as const).map((r) => (
                    <button
                      tabIndex={0}
                      key={r}
                      type="button"
                      aria-pressed={roleFilter === r}
                      onClick={() => setRoleFilter(r)}
                      className={cn(
                        focusRing,
                        chromeText.xs,
                        'h-8 rounded-[var(--radius)] border px-2 font-medium capitalize',
                        roleFilter === r
                          ? 'border-border-strong bg-surface-200 text-ink'
                          : 'border-border-default bg-surface-75 text-ink3 hover:text-ink',
                      )}
                    >
                      {r}
                    </button>
                  ))}
                </div>
              )}
            </div>
          )}

          {problem ? (
            <LoadFailed what="the staff" error={problem} onRetry={onRefresh} />
          ) : cashiers.length === 0 && !loading ? (
            <EmptyState
              icon={<UsersIcon />}
              title="Nobody can sell here yet"
              hint="A manager adds till staff and their PINs in the back office, under Point of sale → Till staff."
            />
          ) : mode === 'quick-pin' ? null : (
            <ul
              role="radiogroup"
              aria-label="Who is selling"
              className="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(12.5rem,1fr))] gap-1.5 p-0"
            >
              {filteredCashiers.map((c) => {
                const on = person?.userId === c.userId;
                const isLast = lastCashierId === c.userId;
                const offlineReady = offlineReadyIds?.has(c.userId) ?? false;
                return (
                  <li key={c.userId} role="none">
                    <button
                      tabIndex={0}
                      type="button"
                      role="radio"
                      aria-checked={on}
                      onClick={() => choose(c.userId)}
                      className={cn(
                        focusRing,
                        'flex min-h-14 w-full touch-manipulation items-center gap-2.5 rounded-[var(--radius)] border px-2.5 py-2 text-start transition-colors motion-reduce:transition-none',
                        on
                          ? 'border-accent bg-accent/10'
                          : 'border-border-default bg-surface-100 hover:border-border-control-hover hover:bg-surface-200',
                      )}
                    >
                      <Monogram name={c.fullName} size="md" />
                      <span className="min-w-0 flex-1">
                        <span className="flex items-center gap-1.5">
                          <bdi className="truncate text-sm font-medium text-ink">{c.fullName}</bdi>
                          {offlineReady && (
                            <span
                              title="Ready for offline unlock (72h)"
                              aria-label="Offline ready"
                              className="size-1.5 shrink-0 rounded-full bg-good"
                            />
                          )}
                        </span>
                        <span
                          className={cn(
                            chromeText.xs,
                            'flex items-center gap-1.5 truncate text-ink3',
                          )}
                        >
                          <span className="truncate">{terminalRoleName(c)}</span>
                          {isLast && (
                            <span className="font-mono text-[0.625rem] text-accent-text uppercase">
                              Last
                            </span>
                          )}
                        </span>
                      </span>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}

          <div className="flex flex-wrap items-end gap-2 pt-1">
            {typingBadge || mode === 'badge' ? (
              <Field label="Badge number" dense className="max-w-xs min-w-44 flex-1">
                <TextInput
                  value={badge}
                  autoFocus={mode === 'badge'}
                  autoComplete="off"
                  placeholder="Scan or type badge ID…"
                  className="min-h-9 font-mono text-sm"
                  onChange={(e) => {
                    setBadge(parseBadgeScan(e.target.value));
                    setPicked('');
                    setRefused(null);
                  }}
                />
              </Field>
            ) : (
              <Btn
                variant="quiet"
                size="sm"
                className="min-h-9 pointer-coarse:min-h-11"
                icon={<IdCardIcon className="size-3.5" />}
                onClick={() => setTypingBadge(true)}
              >
                Type a badge number
              </Btn>
            )}
            <Btn
              variant="quiet"
              size="sm"
              className="min-h-9 pointer-coarse:min-h-11"
              icon={<CameraIcon className="size-3.5" />}
              title={cameraReady ? 'Scan a staff QR badge' : 'Camera QR scanning status'}
              onClick={() => setScanningQr(true)}
            >
              Scan QR card
            </Btn>
            {nfcReady && (
              <Btn
                variant="quiet"
                size="sm"
                className="min-h-9 pointer-coarse:min-h-11"
                icon={<NfcIcon className="size-3.5" />}
                onClick={() => void handleNfcTap()}
              >
                {listeningNfc ? 'Tap NFC card…' : 'Tap NFC card'}
              </Btn>
            )}
          </div>
        </section>

        <TerminalPinPad
          heading={
            mode === 'quick-pin' ? (
              'Quick PIN unlock'
            ) : person ? (
              <bdi>{person.fullName}</bdi>
            ) : badge ? (
              `Badge ${badge}`
            ) : (
              <span className="text-ink3">Pick your name or scan your badge</span>
            )
          }
          pin={pin}
          setPin={setPin}
          showPin={showPin}
          setShowPin={setShowPin}
          refused={refused}
          setRefused={setRefused}
          busy={busy}
          canSubmit={known}
          pinRef={pinRef}
          onSubmit={(e) => void signIn(e)}
        >
          {clockEnabled && (
            <TerminalClock
              offline={offline}
              ready={ready}
              clocked={clocked}
              onClock={(action) => void clock(action)}
            />
          )}
        </TerminalPinPad>
      </div>

      <TerminalLockStatusBar
        offline={offline}
        registerId={registerId}
        offlineCount={offlineReadyIds?.size ?? 0}
        allowQuickPin={allowQuickPin}
        nfcReady={nfcReady}
      />

      {scanningQr && (
        <QrCodeScannerSheet
          title="Scan staff QR badge"
          hint="Point the camera at the QR code on the staff card"
          onClose={() => setScanningQr(false)}
          onDetected={(raw) => {
            setScanningQr(false);
            setMode('badge');
            setTypingBadge(true);
            applyBadge(raw);
          }}
        />
      )}
    </div>
  );
}
