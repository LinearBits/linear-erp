import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { DeleteIcon, IdCardIcon, LockOpenIcon, RefreshCwIcon, UsersIcon } from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, Field, focusRing, TextInput } from '@linearbits/sdk/ui';
import { ErpApiError } from '@erp-platform/api/http';
import { LoadFailed, Monogram } from '@erp/components/CommerceBlocks';
import { errorText } from '../lib/errors';
import { isLikelyOfflineError } from '../lib/offlineQueue';
import { createWedgeDetector } from '../lib/scanner';
import { cashierPinLogin, type CashierSignIn, type TerminalCashier } from '../lib/terminalAuth';
import { terminalRoleName } from '../lib/tillStaff';

const DIGITS = ['1', '2', '3', '4', '5', '6', '7', '8', '9'] as const;
const PIN_MIN = 4;
const PIN_MAX = 8;

/** Why the till stayed locked, in words that say what to do next. */
export function signInProblem(err: unknown): string {
  const said = errorText(err, '').toLowerCase();
  if (said.includes('locked')) return 'Too many wrong PINs. Wait a few minutes, then try again.';
  if (said.includes('not enrolled')) return 'No PIN is set for this person. Ask a manager for one.';
  if (said.includes('badge')) return 'That badge is not known here. Pick your name instead.';
  if (said.includes('not assigned')) return 'This person does not work at this register.';
  if (err instanceof ErpApiError && err.status === 401)
    return 'That PIN is not right. Check it and try again.';
  return errorText(err, 'The till could not sign you in.');
}

/**
 * The locked till: pick a name (or scan a badge), type the PIN. Nobody is
 * picked for you when there is a choice, so a PIN is never tried against
 * somebody else's name.
 */
export function TerminalLock({
  register,
  cashiers,
  loading,
  problem,
  onRefresh,
  onSignedIn,
  offlineUnlock,
}: {
  readonly register: string;
  readonly cashiers: readonly TerminalCashier[];
  readonly loading: boolean;
  readonly problem: string | null;
  readonly onRefresh: () => void;
  readonly onSignedIn: (signIn: CashierSignIn, name: string, pin: string) => void;
  /** Checks the PIN on this device when the server cannot be reached. */
  readonly offlineUnlock?:
    | ((input: {
        readonly pin: string;
        readonly userId?: string | undefined;
        readonly badgeId?: string | undefined;
      }) => Promise<CashierSignIn>)
    | undefined;
}) {
  const [picked, setPicked] = useState('');
  const [badge, setBadge] = useState('');
  const [typingBadge, setTypingBadge] = useState(false);
  const [pin, setPin] = useState('');
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<string | null>(null);
  const pinRef = useRef<HTMLInputElement>(null);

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
  const known = Boolean(person) || badge.trim() !== '';

  const choose = (userId: string) => {
    setPicked(userId);
    setBadge('');
    setTypingBadge(false);
    setPin('');
    setRefused(null);
    pinRef.current?.focus();
  };

  // A badge reader types like a barcode scanner; its Enter must not send what
  // landed in the PIN box.
  const scanned = useCallback((code: string) => {
    setBadge(code.trim());
    setPicked('');
    setPin('');
    setRefused(null);
    pinRef.current?.focus();
  }, []);
  useEffect(() => {
    const wedge = createWedgeDetector();
    const onKey = (e: KeyboardEvent) => {
      const code = wedge.feed(e.key, e.timeStamp);
      if (code === null) return;
      e.preventDefault();
      e.stopPropagation();
      scanned(code);
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [scanned]);

  const press = (digit: string) => {
    setRefused(null);
    setPin((now) => (now.length < PIN_MAX ? now + digit : now));
  };

  const signIn = async (e: FormEvent) => {
    e.preventDefault();
    if (busy || !known || pin.length < PIN_MIN) return;
    setBusy(true);
    setRefused(null);
    try {
      const input = {
        pin,
        ...(badge.trim() ? { badgeId: badge.trim() } : { userId: person?.userId }),
      };
      const result = await cashierPinLogin(input).catch((err: unknown) => {
        if (offlineUnlock && isLikelyOfflineError(err)) return offlineUnlock(input);
        throw err;
      });
      onSignedIn(
        result,
        cashiers.find((c) => c.userId === result.userId)?.fullName ?? person?.fullName ?? 'Cashier',
        pin,
      );
    } catch (err) {
      setRefused(signInProblem(err));
      setPin('');
      setBusy(false);
      pinRef.current?.focus();
    }
  };

  const key = cn(
    focusRing,
    'grid min-h-14 touch-manipulation place-items-center rounded-[var(--radius)] border border-edge bg-panel text-xl font-semibold text-ink tabular-nums hover:border-border-control-hover active:bg-panel2',
  );

  return (
    <div className="m-auto grid w-full max-w-5xl gap-x-12 gap-y-6 p-4 sm:p-8 md:grid-cols-[minmax(0,1fr)_20rem]">
      <section aria-label="Staff" className="min-w-0 space-y-4">
        <header className="flex items-start justify-between gap-3">
          <div>
            <h1 className="text-2xl font-semibold text-ink">Who is selling?</h1>
            <p className="text-sm text-ink3">{register}</p>
          </div>
          <Btn
            variant="quiet"
            className="min-h-10 pointer-coarse:min-h-11"
            icon={<RefreshCwIcon className="size-4" />}
            loading={loading}
            onClick={onRefresh}
          >
            Refresh
          </Btn>
        </header>

        {problem ? (
          <LoadFailed what="the staff" error={problem} onRetry={onRefresh} />
        ) : cashiers.length === 0 && !loading ? (
          <EmptyState
            icon={<UsersIcon />}
            title="Nobody can sell here yet"
            hint="A manager adds till staff and their PINs in the back office, under Point of sale → Till staff."
          />
        ) : (
          <ul
            role="radiogroup"
            aria-label="Who is selling"
            className="m-0 grid list-none grid-cols-[repeat(auto-fill,minmax(13rem,1fr))] gap-2 p-0"
          >
            {cashiers.map((c) => {
              const on = person?.userId === c.userId;
              return (
                <li key={c.userId} role="none">
                  <button
                    type="button"
                    role="radio"
                    aria-checked={on}
                    onClick={() => choose(c.userId)}
                    className={cn(
                      focusRing,
                      'flex min-h-16 w-full touch-manipulation items-center gap-3 rounded-[var(--radius)] border px-3 py-2 text-start transition-colors motion-reduce:transition-none',
                      on
                        ? 'border-[var(--eh-ink)] bg-[var(--eh-soft)]'
                        : 'border-edge bg-panel hover:border-border-control-hover',
                    )}
                  >
                    <Monogram name={c.fullName} size="lg" />
                    <span className="min-w-0">
                      <bdi className="block truncate text-base font-medium text-ink">
                        {c.fullName}
                      </bdi>
                      <span className={cn(chromeText.sm, 'block truncate text-ink3')}>
                        {terminalRoleName(c)}
                      </span>
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
        )}

        {typingBadge ? (
          <Field label="Badge number" dense className="max-w-xs">
            <TextInput
              value={badge}
              autoFocus
              autoComplete="off"
              className="min-h-11"
              onChange={(e) => {
                setBadge(e.target.value);
                setPicked('');
                setRefused(null);
              }}
            />
          </Field>
        ) : (
          <Btn
            variant="quiet"
            className="min-h-10 pointer-coarse:min-h-11"
            icon={<IdCardIcon className="size-4" />}
            onClick={() => setTypingBadge(true)}
          >
            Type a badge number
          </Btn>
        )}
      </section>

      <form onSubmit={(e) => void signIn(e)} className="space-y-3" aria-label="Unlock the till">
        <p className="min-h-6 truncate text-base font-medium text-ink" aria-live="polite">
          {person ? (
            <bdi>{person.fullName}</bdi>
          ) : badge ? (
            `Badge ${badge}`
          ) : (
            <span className="text-ink3">Pick your name or scan your badge</span>
          )}
        </p>
        <Field label="PIN" error={refused ?? undefined}>
          <TextInput
            ref={pinRef}
            type="password"
            inputMode="none"
            value={pin}
            onChange={(e) => {
              setPin(e.target.value.replace(/\D/g, '').slice(0, PIN_MAX));
              setRefused(null);
            }}
            className="min-h-14 text-center font-mono text-2xl tracking-[0.4em]"
            autoComplete="off"
            autoFocus
          />
        </Field>
        <div className="grid grid-cols-3 gap-2" dir="ltr">
          {DIGITS.map((digit) => (
            <button key={digit} type="button" onClick={() => press(digit)} className={key}>
              {digit}
            </button>
          ))}
          <button
            type="button"
            onClick={() => setPin('')}
            className={cn(key, 'text-sm font-medium text-ink2')}
          >
            Clear
          </button>
          <button type="button" onClick={() => press('0')} className={key}>
            0
          </button>
          <button
            type="button"
            aria-label="Delete the last digit"
            onClick={() => setPin((now) => now.slice(0, -1))}
            className={cn(key, 'text-ink2')}
          >
            <DeleteIcon aria-hidden="true" className="size-5" />
          </button>
        </div>
        <Btn
          type="submit"
          variant="primary"
          className="min-h-14 w-full text-base"
          loading={busy}
          disabled={busy || !known || pin.length < PIN_MIN}
          icon={<LockOpenIcon className="size-4" />}
        >
          {busy ? 'Checking…' : 'Unlock the till'}
        </Btn>
      </form>
    </div>
  );
}
