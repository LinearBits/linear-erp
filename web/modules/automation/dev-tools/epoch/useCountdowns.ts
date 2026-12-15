import { useCallback, useEffect, useState } from 'react';
import { epochKey, makeId, playChime, sanitizeCountdowns, type Countdown } from './sidebar-tools';

/**
 * Countdowns and their alarms. Owned by the board (not the sidebar) so alarms
 * keep firing while the sidebar is unmounted in the compact layout; `now` is
 * the board's one-second tick.
 */
export function useCountdowns(now: number) {
  const [countdowns, setCountdowns] = useState<Countdown[]>([]);

  useEffect(() => {
    const loadStored = () => {
      try {
        const raw = window.localStorage.getItem(epochKey('epoc-countdowns'));
        if (raw) setCountdowns(sanitizeCountdowns(JSON.parse(raw)));
      } catch {
        // Ignore malformed storage; no countdowns stand.
      }
    };
    loadStored();
  }, []);

  const writeCountdowns = useCallback((next: Countdown[]) => {
    try {
      window.localStorage.setItem(epochKey('epoc-countdowns'), JSON.stringify(next));
    } catch {
      // Non-fatal.
    }
  }, []);

  const addCountdown = useCallback(
    (label: string, target: number) => {
      setCountdowns((previous) => {
        const next = [{ id: makeId(), label, target, alarm: false }, ...previous].slice(0, 20);
        writeCountdowns(next);
        return next;
      });
    },
    [writeCountdowns],
  );

  const removeCountdown = useCallback(
    (id: string) => {
      setCountdowns((previous) => {
        const next = previous.filter((entry) => entry.id !== id);
        writeCountdowns(next);
        return next;
      });
    },
    [writeCountdowns],
  );

  const toggleAlarm = useCallback(
    (id: string) => {
      setCountdowns((previous) => {
        const next = previous.map((entry) =>
          entry.id === id ? { ...entry, alarm: !entry.alarm, firedAt: undefined } : entry,
        );
        const target = next.find((entry) => entry.id === id);
        if (
          target?.alarm &&
          typeof Notification !== 'undefined' &&
          Notification.permission === 'default'
        ) {
          void Notification.requestPermission();
        }
        writeCountdowns(next);
        return next;
      });
    },
    [writeCountdowns],
  );

  useEffect(() => {
    const fireDueAlarms = () => {
      const due = countdowns.filter(
        (entry) => entry.alarm && !entry.firedAt && entry.target <= now,
      );
      if (!due.length) return;

      due.forEach((entry) => {
        const chimeOk = playChime();
        let notificationOk = false;
        if (typeof Notification !== 'undefined' && Notification.permission === 'granted') {
          try {
            new Notification('epocTime', { body: `${entry.label} — time's up`, tag: entry.id });
            notificationOk = true;
          } catch {
            notificationOk = false;
          }
        }
        if (!chimeOk && !notificationOk) return;

        setCountdowns((previous) => {
          const next = previous.map((item) =>
            item.id === entry.id ? { ...item, firedAt: now } : item,
          );
          writeCountdowns(next);
          return next;
        });
      });
    };
    fireDueAlarms();
  }, [now, countdowns, writeCountdowns]);

  // Bookmarks/countdowns can be edited from another tab (or restored via the
  // Settings panel's import flow); re-hydrate countdowns here so a stale
  // in-memory copy in this tab doesn't silently resurrect a removed alarm.
  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.key !== epochKey('epoc-countdowns') || event.storageArea !== window.localStorage)
        return;
      try {
        setCountdowns(event.newValue ? sanitizeCountdowns(JSON.parse(event.newValue)) : []);
      } catch {
        // Ignore malformed writes from elsewhere.
      }
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, []);

  return { countdowns, addCountdown, removeCountdown, toggleAlarm };
}
