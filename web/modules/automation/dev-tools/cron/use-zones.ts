import { useMemo } from 'react';
import { useClockTick, useMounted } from './use-mounted';

/**
 * The reference clock. Null until hydrated so the server and the first client
 * render agree, then ticking so row 1 never keeps a stale "next" highlight.
 */
export function useNow() {
  const tick = useClockTick();
  return useMemo(() => (tick === null ? null : new Date()), [tick]);
}

function zoneList(systemTz: string) {
  let all: string[] = [];
  try {
    const supported = (Intl as unknown as { supportedValuesOf?: (k: string) => string[] })
      .supportedValuesOf;
    if (supported) all = supported('timeZone');
  } catch {
    all = [];
  }
  if (!all.length)
    all = [
      'UTC',
      'America/New_York',
      'America/Chicago',
      'America/Los_Angeles',
      'Europe/London',
      'Asia/Tokyo',
    ];
  return [systemTz, 'UTC', ...all.filter((z) => z !== systemTz && z !== 'UTC')];
}

/**
 * The server has no local timezone — it resolves to UTC — so reading Intl during
 * render would disagree with the browser and break hydration. Both sides render
 * UTC first; the real zone arrives after mount.
 */
export function useSystemTz() {
  const mounted = useMounted();
  const systemTz = useMemo(() => {
    if (!mounted) return 'UTC';
    try {
      return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
    } catch {
      return 'UTC';
    }
  }, [mounted]);
  const zones = useMemo(() => (mounted ? zoneList(systemTz) : ['UTC']), [mounted, systemTz]);
  return { systemTz, zones };
}
