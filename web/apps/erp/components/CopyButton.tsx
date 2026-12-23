import { useCallback, useEffect, useRef, useState } from 'react';
import { CheckIcon, CopyIcon, XIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';

const COPY_ANNOUNCEMENT_TOKEN = createRuntimeToken<{ last: string }>('erp:copy-announcement');

function uniqueAnnouncement(runtime: AppRuntime, base: string): string {
  const state = runtime.get(COPY_ANNOUNCEMENT_TOKEN, () => ({ last: '' }));
  const next = base === state.last ? `${base}\u00A0` : base;
  state.last = next;
  return next;
}

function legacyCopy(text: string): boolean {
  if (typeof document === 'undefined') return false;
  const previousFocus =
    document.activeElement instanceof HTMLElement ? document.activeElement : null;
  const field = document.createElement('textarea');
  field.value = text;
  field.setAttribute('readonly', '');
  field.style.cssText = 'position:fixed;inset-block-start:0;opacity:0;pointer-events:none';
  document.body.append(field);
  field.select();
  try {
    return typeof document.execCommand === 'function' && document.execCommand('copy');
  } catch {
    return false;
  } finally {
    field.remove();
    previousFocus?.focus({ preventScroll: true });
  }
}

export async function writeTextToClipboard(text: string): Promise<boolean> {
  try {
    if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    // Fall through to legacy synchronous fallback below.
  }
  return legacyCopy(text);
}

export interface CopyButtonProps {
  /** Exact text written to the clipboard. */
  readonly value: string;
  /** Accessible label naming what is copied (e.g. "Copy email", "Copy JSON"). */
  readonly label?: string | undefined;
  /** Optional visible button text beside the icon. */
  readonly text?: string | undefined;
  /** When true, fades in on container hover/focus on hover-capable pointers and stays visible on touch. */
  readonly revealOnHover?: boolean | undefined;
  readonly className?: string | undefined;
  readonly onCopied?: ((ok: boolean) => void) | undefined;
}

/**
 * Accessible copy-to-clipboard button with checkmark feedback and an external
 * `role="status"` live announcement region (ported from Supabase Studio
 * `CellCopyButton` + Modern Web Guidance copy-button semantics).
 */
export function CopyButton({
  value,
  label = 'Copy value',
  text,
  revealOnHover = false,
  className,
  onCopied,
}: CopyButtonProps) {
  const runtime = useAppRuntime();
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle');
  const [statusMessage, setStatusMessage] = useState('');
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (timerRef.current) clearTimeout(timerRef.current);
    };
  }, []);

  const handleCopy = useCallback(async () => {
    if (!value) return;
    if (timerRef.current) clearTimeout(timerRef.current);
    const ok = await writeTextToClipboard(value);
    if (!mountedRef.current) return;
    setState(ok ? 'copied' : 'failed');
    setStatusMessage(uniqueAnnouncement(runtime, ok ? 'Copied' : 'Copy failed'));
    onCopied?.(ok);
    timerRef.current = setTimeout(() => {
      if (!mountedRef.current) return;
      setState('idle');
      setStatusMessage('');
      timerRef.current = null;
    }, 2000);
  }, [runtime, value, onCopied]);

  return (
    <span className="erp-copy relative inline-flex shrink-0 items-center">
      <button
        tabIndex={0}
        type="button"
        onClick={(event) => {
          event.stopPropagation();
          void handleCopy();
        }}
        data-copied={state === 'copied' ? '' : undefined}
        data-failed={state === 'failed' ? '' : undefined}
        aria-label={text ? undefined : label}
        title={state === 'copied' ? 'Copied' : state === 'failed' ? 'Copy failed' : label}
        className={cn(
          focusRing,
          chromeText.xs,
          'inline-flex min-h-6 min-w-6 items-center justify-center gap-1 rounded-[calc(var(--radius)-2px)] px-1 text-ink3 transition-colors hover:bg-panel2 hover:text-ink',
          revealOnHover && 'erp-copy-reveal',
          state === 'copied' && 'text-good',
          state === 'failed' && 'text-bad',
          className,
        )}
      >
        {state === 'copied' ? (
          <CheckIcon aria-hidden="true" className="size-3.5 shrink-0" />
        ) : state === 'failed' ? (
          <XIcon aria-hidden="true" className="size-3.5 shrink-0" />
        ) : (
          <CopyIcon aria-hidden="true" className="size-3.5 shrink-0" />
        )}
        {text && <span>{state === 'copied' ? 'Copied' : text}</span>}
      </button>
      <span
        role="status"
        aria-live="polite"
        className={cn('pointer-events-none sr-only', statusMessage ? 'opacity-100' : 'opacity-0')}
      >
        {statusMessage}
      </span>
    </span>
  );
}
