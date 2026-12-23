import { useCallback, useSyncExternalStore } from 'react';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { getFontsVersion, subscribeFonts } from '../lib/fontReadiness';

const serverVersion = () => 0;

/** Add to the dependencies of anything memoising measured text layout. */
export function useFontsVersion(): number {
  const runtime = useAppRuntime();
  const subscribe = useCallback(
    (listener: () => void) => subscribeFonts(listener, runtime),
    [runtime],
  );
  const getSnapshot = useCallback(() => getFontsVersion(runtime), [runtime]);
  return useSyncExternalStore(subscribe, getSnapshot, serverVersion);
}
