import { useEffect, useRef } from 'react';

/** Calls `tick` every `ms` while `active` and the tab is visible. */
export function usePolling(active: boolean, tick: () => void, ms: number): void {
  const latest = useRef(tick);
  useEffect(() => {
    latest.current = tick;
  });
  useEffect(() => {
    if (!active) return undefined;
    const id = window.setInterval(() => {
      if (document.visibilityState === 'visible') latest.current();
    }, ms);
    return () => window.clearInterval(id);
  }, [active, ms]);
}
