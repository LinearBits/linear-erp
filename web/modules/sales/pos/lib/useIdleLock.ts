import { useEffect, useRef } from 'react';

const TOUCHES = ['pointerdown', 'keydown', 'wheel'] as const;

const holds = new Set<symbol>();

/**
 * Keeps the till from locking itself while `active`: locking drops the payment
 * in hand, and with it the only safe way to send an unconfirmed sale again or
 * to use the approval a manager is about to give.
 */
export function useHoldIdleLock(active: boolean): void {
  useEffect(() => {
    if (!active) return undefined;
    const hold = Symbol('till in use');
    holds.add(hold);
    return () => {
      holds.delete(hold);
    };
  }, [active]);
}

/**
 * Calls `onIdle` once nobody has touched the till for `minutes`; 0 never does.
 * It compares clock times, so a device that slept through the limit locks as
 * it wakes.
 */
export function useIdleLock(minutes: number, onIdle: () => void): void {
  const idle = useRef(onIdle);
  useEffect(() => {
    idle.current = onIdle;
  });
  useEffect(() => {
    if (!(minutes > 0)) return undefined;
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
  }, [minutes]);
}
