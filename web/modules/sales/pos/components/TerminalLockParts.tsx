import {
  DeleteIcon,
  EyeIcon,
  EyeOffIcon,
  LockOpenIcon,
  ShoppingCartIcon,
  WifiIcon,
  WifiOffIcon,
} from 'lucide-react';
import { type FormEvent, type ReactNode, type RefObject } from 'react';
import { Btn, chromeText, cn, Field, focusRing, TextInput } from '@linearbits/sdk/ui';
import { erpModulePath } from '@erp/erpPaths';
import { CopyButton } from '@erp/components/CopyButton';

const DIGITS = ['1', '2', '3', '4', '5', '6', '7', '8', '9'] as const;
export const PIN_MIN = 4;
export const PIN_MAX = 8;

/** PIN entry form and touch keypad shared by Staff, Quick PIN, and Badge/QR/NFC sign-in. */
export function TerminalPinPad({
  heading,
  pin,
  setPin,
  showPin,
  setShowPin,
  refused,
  setRefused,
  busy,
  canSubmit,
  pinRef,
  onSubmit,
  children,
}: {
  readonly heading: React.ReactNode;
  readonly pin: string;
  readonly setPin: (next: string | ((now: string) => string)) => void;
  readonly showPin: boolean;
  readonly setShowPin: (next: boolean | ((v: boolean) => boolean)) => void;
  readonly refused: string | null;
  readonly setRefused: (next: string | null) => void;
  readonly busy: boolean;
  readonly canSubmit: boolean;
  readonly pinRef: RefObject<HTMLInputElement | null>;
  readonly onSubmit: (e: FormEvent) => void;
  readonly children?: ReactNode;
}) {
  const press = (digit: string) => {
    setRefused(null);
    setPin((now) => (now.length < PIN_MAX ? now + digit : now));
  };

  const key = cn(
    focusRing,
    'grid min-h-12 touch-manipulation place-items-center rounded-[var(--radius)] border border-border-default bg-surface-100 text-lg font-semibold text-ink tabular-nums transition-colors hover:border-border-control-hover hover:bg-surface-200 active:bg-surface-300',
  );

  return (
    <form
      onSubmit={onSubmit}
      className="space-y-2.5 rounded-[var(--radius)] border border-border-default bg-surface-100 p-3.5"
      aria-label="Unlock the till"
    >
      <p className="min-h-5 truncate text-sm font-medium text-ink" aria-live="polite">
        {heading}
      </p>

      <div className="relative">
        <Field label="PIN" error={refused ?? undefined}>
          <TextInput
            ref={pinRef}
            type={showPin ? 'text' : 'password'}
            inputMode="none"
            value={pin}
            onChange={(e) => {
              setPin(e.target.value.replace(/\D/g, '').slice(0, PIN_MAX));
              setRefused(null);
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') {
                setPin('');
                setRefused(null);
              }
            }}
            className="min-h-12 pe-10 text-center font-mono text-xl tracking-[0.35em]"
            autoComplete="off"
            autoFocus
          />
        </Field>
        <button
          tabIndex={0}
          type="button"
          aria-label={showPin ? 'Hide PIN' : 'Show PIN'}
          onClick={() => setShowPin((v) => !v)}
          className={cn(
            focusRing,
            'absolute end-1.5 top-[1.75rem] grid size-8 place-items-center rounded text-ink3 hover:bg-surface-200 hover:text-ink',
          )}
        >
          {showPin ? (
            <EyeOffIcon aria-hidden="true" className="size-4" />
          ) : (
            <EyeIcon aria-hidden="true" className="size-4" />
          )}
        </button>
      </div>

      <div className="grid grid-cols-3 gap-1.5" dir="ltr">
        {DIGITS.map((digit) => (
          <button
            tabIndex={0}
            key={digit}
            type="button"
            onClick={() => press(digit)}
            className={key}
          >
            {digit}
          </button>
        ))}
        <button
          tabIndex={0}
          type="button"
          onClick={() => setPin('')}
          className={cn(key, 'text-xs font-medium text-ink2 uppercase')}
        >
          Clear
        </button>
        <button tabIndex={0} type="button" onClick={() => press('0')} className={key}>
          0
        </button>
        <button
          tabIndex={0}
          type="button"
          aria-label="Delete the last digit"
          onClick={() => setPin((now) => now.slice(0, -1))}
          className={cn(key, 'text-ink2')}
        >
          <DeleteIcon aria-hidden="true" className="size-4" />
        </button>
      </div>
      <Btn
        type="submit"
        variant="primary"
        className="min-h-11 w-full text-sm font-medium"
        loading={busy}
        disabled={busy || !canSubmit || pin.length < PIN_MIN}
        icon={<LockOpenIcon className="size-4" />}
      >
        {busy ? 'Checking…' : 'Unlock the till'}
      </Btn>
      {children}
    </form>
  );
}

/** Supabase-Studio-style compact status bar at the bottom of the locked terminal. */
export function TerminalLockStatusBar({
  offline,
  registerId,
  offlineCount,
  allowQuickPin,
  nfcReady,
}: {
  readonly offline: boolean;
  readonly registerId?: string | undefined;
  readonly offlineCount: number;
  readonly allowQuickPin: boolean;
  readonly nfcReady: boolean;
}) {
  return (
    <footer
      className={cn(
        chromeText.xs,
        'flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius)] border border-border-default bg-surface-75 px-3 py-1.5 text-ink3',
      )}
    >
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span className="inline-flex items-center gap-1 font-mono text-[0.6875rem]">
          {offline ? (
            <WifiOffIcon aria-hidden="true" className="size-3 text-warn" />
          ) : (
            <WifiIcon aria-hidden="true" className="size-3 text-good" />
          )}
          {offline ? 'Offline cache' : 'Connected'}
        </span>
        {registerId && (
          <span className="inline-flex items-center gap-1 font-mono text-[0.6875rem]">
            REG {registerId.slice(0, 8)}
            <CopyButton value={registerId} label="Copy register ID" />
          </span>
        )}
        {offlineCount > 0 && (
          <span className="font-mono text-[0.6875rem] tabular-nums">
            {offlineCount} offline-ready
          </span>
        )}
        <span className="hidden font-mono text-[0.6875rem] sm:inline">
          Methods: PIN{allowQuickPin ? ' · Quick PIN' : ''} · Badge · QR
          {nfcReady ? ' · NFC' : ''}
        </span>
      </div>
      <div className="flex items-center gap-3">
        <span className="hidden font-mono text-[0.6875rem] md:inline">
          <kbd className="erp-kbd">0–9</kbd> <kbd className="erp-kbd">Enter</kbd>{' '}
          <kbd className="erp-kbd">Esc</kbd>
        </span>
        <a
          href={erpModulePath('pos', 'sell')}
          className="inline-flex items-center gap-1 font-medium text-ink2 hover:text-ink hover:underline"
        >
          <ShoppingCartIcon aria-hidden="true" className="size-3" />
          Back-office till
        </a>
      </div>
    </footer>
  );
}
