import { useEffect, useLayoutEffect, type ReactNode } from 'react';
import { cn } from '@linearbits/sdk/ui';
import './register.css';

type Audience = 'staff' | 'shopper';

const open: Audience[] = [];

function mark() {
  const root = document.documentElement;
  const top = open[open.length - 1];
  if (!top) delete root.dataset['posRegister'];
  else root.dataset['posRegister'] = top === 'staff' ? 'true' : 'shopper';
}

/** Hides the app frame behind a screen that takes the whole window, and names the browser tab. */
export function useWholeWindow(title: string, audience: Audience = 'staff'): void {
  useEffect(() => {
    const previous = document.title;
    document.title = `${title} · LinearBits`;
    return () => {
      document.title = previous;
    };
  }, [title]);
  useLayoutEffect(() => {
    open.push(audience);
    mark();
    return () => {
      open.splice(open.lastIndexOf(audience), 1);
      mark();
    };
  }, [audience]);
}

/** Keeps the device from dimming while a till or the shopper's screen is up. */
function useAwake(): void {
  useEffect(() => {
    if (!('wakeLock' in navigator)) return undefined;
    let gone = false;
    let lock: WakeLockSentinel | null = null;
    const hold = () => {
      if (document.visibilityState !== 'visible' || (lock && !lock.released)) return;
      navigator.wakeLock.request('screen').then(
        (next) => {
          if (gone) void next.release();
          else lock = next;
        },
        () => undefined,
      );
    };
    hold();
    document.addEventListener('visibilitychange', hold);
    return () => {
      gone = true;
      document.removeEventListener('visibilitychange', hold);
      void lock?.release();
    };
  }, []);
}

/** A screen that runs a device on its own: the paired terminal, or the one a shopper reads. */
export function KioskFrame({
  title,
  audience = 'staff',
  bar,
  children,
  className,
}: {
  /** The browser tab's title. */
  readonly title: string;
  readonly audience?: Audience;
  readonly bar: ReactNode;
  readonly children: ReactNode;
  readonly className?: string;
}) {
  useWholeWindow(title, audience);
  useAwake();
  return (
    <div className="pos-register" data-erp-hue="emerald">
      <header className="flex min-h-14 shrink-0 flex-wrap items-center gap-x-3 gap-y-1 border-b border-edge bg-panel px-4 py-2">
        {bar}
      </header>
      <main className={cn('flex min-h-0 flex-1 flex-col overflow-y-auto', className)}>
        {children}
      </main>
    </div>
  );
}
