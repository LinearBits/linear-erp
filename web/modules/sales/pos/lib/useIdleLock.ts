import { useEffect, useRef } from 'react';

const TOUCHES = ['pointerdown', 'keydown', 'wheel'] as const;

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
