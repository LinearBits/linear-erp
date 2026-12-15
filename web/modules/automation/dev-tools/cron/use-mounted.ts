import { useSyncExternalStore } from 'react';

const subscribe = () => () => {};
const onClient = () => true;
const onServer = () => false;

/**
 * True once hydrated, false on the server and during the hydration render.
 *
 * Deliberately not `useEffect(() => setMounted(true))`: a synchronous setState in
 * an effect trips react-hooks/set-state-in-effect, and deferring it with
 * requestAnimationFrame silently breaks in a BACKGROUND TAB — rAF never fires
 * until the tab is focused, so anything gated on it stays unmounted for a user
 * who opened the page in a new tab. useSyncExternalStore has neither problem.
 */
export function useMounted() {
  return useSyncExternalStore(subscribe, onClient, onServer);
}

const TICK_MS = 30_000;

const clock = {
  subscribe(onChange: () => void) {
    const id = setInterval(onChange, TICK_MS);
    return () => clearInterval(id);
  },
  // The snapshot must be referentially stable between ticks, so bucket the clock
  // rather than returning a fresh Date on every read.
  snapshot: () => Math.floor(Date.now() / TICK_MS),
  server: () => null,
};

/** The current time, bucketed to 30s. Null until hydrated. */
export function useClockTick() {
  return useSyncExternalStore(clock.subscribe, clock.snapshot, clock.server);
}
