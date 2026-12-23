import { useEffect, useRef } from 'react';
import { createRuntimeToken } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';

const TOUCHES = ['pointerdown', 'keydown', 'wheel'] as const;

const IDLE_LOCK_HOLDS_TOKEN = createRuntimeToken<Set<symbol>>('erp:pos-idle-lock-holds');

/**
 * Keeps the till from locking itself while `active`: locking drops the payment
 * in hand, and with it the only safe way to send an unconfirmed sale again or
 * to use the approval a manager is about to give.
 */
export function useHoldIdleLock(active: boolean): void {
  const runtime = useAppRuntime();
  useEffect(() => {
    if (!active) return undefined;
    const holds = runtime.get(IDLE_LOCK_HOLDS_TOKEN, (rt) => {
      const set = new Set<symbol>();
      rt.onAccountReset(() => {
        set.clear();
      });
      return set;
    });
    const hold = Symbol('till in use');
    holds.add(hold);
    return () => {
      holds.delete(hold);
    };
  }, [runtime, active]);
}

/**
 * Calls `onIdle` once nobody has touched the till for `minutes`; 0 never does.
 * It compares clock times, so a device that slept through the limit locks as
 * it wakes.
 */
export function useIdleLock(minutes: number, onIdle: () => void): void {
  const runtime = useAppRuntime();
  const idle = useRef(onIdle);
  useEffect(() => {
    idle.current = onIdle;
  });
  useEffect(() => {
    if (!(minutes > 0)) return undefined;
    const holds = runtime.get(IDLE_LOCK_HOLDS_TOKEN, (rt) => {
      const set = new Set<symbol>();
      rt.onAccountReset(() => {
        set.clear();
      });
      return set;
    });
    let last = Date.now();
    const touched = () => {
      last = Date.now();
    };
    const check = () => {
      if (holds.size > 0) last = Date.now();
      if (Date.now() - last < minutes * 60_000) return;
      last = Date.now();
      idle.current();
    };
    const timer = window.setInterval(check, 5_000);
    for (const type of TOUCHES) window.addEventListener(type, touched, true);
    return () => {
      window.clearInterval(timer);
      for (const type of TOUCHES) window.removeEventListener(type, touched, true);
    };
  }, [runtime, minutes]);
}
