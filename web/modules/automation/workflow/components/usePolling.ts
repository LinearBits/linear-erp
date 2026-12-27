import { useEffect, useRef } from 'react';

/** A run waits for a decision or a time, often for days. */
export const WAITING_POLL_MS = 60_000;

/** Calls `tick` every `ms` while `active` and the tab is visible. */
export function usePolling(active: boolean, tick: () => void, ms: number): void {
  const tickRef = useRef(tick);
  useEffect(() => {
    tickRef.current = tick;
  });
  useEffect(() => {
    if (!active) return;
    const id = window.setInterval(() => {
      if (document.visibilityState === 'visible') tickRef.current();
    }, ms);
    return () => window.clearInterval(id);
  }, [active, ms]);
}
