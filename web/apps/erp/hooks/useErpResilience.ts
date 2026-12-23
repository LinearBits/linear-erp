import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { probeBackend } from '@/lib/network/backendStatus';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import {
  getClockSkewState,
  listenForClockSkewEvents,
  subscribeClockSkew,
  type ClockSkewSnapshot,
} from '@erp-platform/api/clockSkew';

const CLOCK_SKEW_DISMISSED_KEY = 'lb:erp:clock-skew-dismissed';

function readDismissed(): boolean {
  try {
    return (
      typeof sessionStorage !== 'undefined' &&
      sessionStorage.getItem(CLOCK_SKEW_DISMISSED_KEY) === '1'
    );
  } catch {
    return false;
  }
}

function writeDismissed(): void {
  try {
    if (typeof sessionStorage !== 'undefined') {
      sessionStorage.setItem(CLOCK_SKEW_DISMISSED_KEY, '1');
    }
  } catch {
    // Ignore storage quota or sandbox restrictions.
  }
}

export interface ErpResilienceState {
  readonly isOnline: boolean;
  readonly checkingConnection: boolean;
  readonly reconnectedRecently: boolean;
  readonly retryConnection: () => Promise<boolean>;
  readonly clockSkew: ClockSkewSnapshot;
  readonly showClockSkew: boolean;
  readonly dismissClockSkew: () => void;
}

/**
 * Tracks browser connectivity, passive HTTP server-clock skew, and recovery
 * state for the ERP operational resilience strip.
 */
export function useErpResilience(): ErpResilienceState {
  const runtime = useAppRuntime();
  const [isOnline, setIsOnline] = useState<boolean>(() =>
    typeof navigator === 'undefined' ? true : navigator.onLine !== false,
  );
  const [checkingConnection, setCheckingConnection] = useState(false);
  const [reconnectedRecently, setReconnectedRecently] = useState(false);
  const [clockSkewDismissed, setClockSkewDismissed] = useState<boolean>(readDismissed);

  const subscribeSkew = useCallback(
    (listener: () => void) => subscribeClockSkew(listener, runtime),
    [runtime],
  );
  const getSkewSnapshot = useCallback(() => getClockSkewState(runtime), [runtime]);
  const clockSkew = useSyncExternalStore(subscribeSkew, getSkewSnapshot, getSkewSnapshot);

  useEffect(() => listenForClockSkewEvents(runtime), [runtime]);

  useEffect(() => {
    if (typeof window === 'undefined') return undefined;
    let clearTimer: ReturnType<typeof setTimeout> | null = null;
    const onOffline = () => {
      if (clearTimer) clearTimeout(clearTimer);
      setReconnectedRecently(false);
      setIsOnline(false);
    };
    const onOnline = () => {
      setIsOnline(true);
      setReconnectedRecently(true);
      if (clearTimer) clearTimeout(clearTimer);
      clearTimer = setTimeout(() => setReconnectedRecently(false), 3500);
    };
    window.addEventListener('offline', onOffline);
    window.addEventListener('online', onOnline);
    return () => {
      if (clearTimer) clearTimeout(clearTimer);
      window.removeEventListener('offline', onOffline);
      window.removeEventListener('online', onOnline);
    };
  }, []);

  const retryTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      if (retryTimerRef.current) clearTimeout(retryTimerRef.current);
    };
  }, []);

  const retryConnection = useCallback(async (): Promise<boolean> => {
    setCheckingConnection(true);
    try {
      const reachable = await probeBackend(runtime);
      if (reachable) {
        setIsOnline(true);
        setReconnectedRecently(true);
        if (retryTimerRef.current) clearTimeout(retryTimerRef.current);
        retryTimerRef.current = setTimeout(() => {
          retryTimerRef.current = null;
          setReconnectedRecently(false);
        }, 3500);
      } else {
        setIsOnline(false);
      }
      return reachable;
    } finally {
      setCheckingConnection(false);
    }
  }, [runtime]);

  const dismissClockSkew = useCallback(() => {
    writeDismissed();
    setClockSkewDismissed(true);
  }, []);

  return {
    isOnline,
    checkingConnection,
    reconnectedRecently,
    retryConnection,
    clockSkew,
    showClockSkew: clockSkew.skewed && !clockSkewDismissed,
    dismissClockSkew,
  };
}
