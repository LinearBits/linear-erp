import { useSyncExternalStore } from 'react';
import { getFontsVersion, subscribeFonts } from '../lib/fontReadiness';

const serverVersion = () => 0;

/** Add to the dependencies of anything memoising measured text layout. */
export function useFontsVersion(): number {
  return useSyncExternalStore(subscribeFonts, getFontsVersion, serverVersion);
}
