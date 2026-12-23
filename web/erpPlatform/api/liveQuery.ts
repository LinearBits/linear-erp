/**
 * Query options for a read of live workspace data made by one open screen:
 * nothing outlives the screen (these keys do not name the workspace), a session
 * refresh never replaces what the person is editing, and a lost connection
 * reports a failure, or reads this device, instead of pausing the read.
 */
export const LIVE_QUERY = {
  staleTime: 'static',
  gcTime: 0,
  retry: false,
  networkMode: 'always',
} as const;
