import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ChangeEvent,
  type SetStateAction,
} from 'react';
import { downloadBlob } from '@/lib/utils/downloadBlob';
import type { CodeLanguage } from '../shared/code-languages';
import { useCopied } from '../shared/useCopied';
import {
  icsForMoment,
  isValidZone,
  listTimeZones,
  parseNaturalJump,
  zoneCity,
} from './time-extras';
import { epochKey } from './sidebar-tools';
import { epochSummary, momentSearch, readStoredEpoch, sharedEpochLink } from './epoch-storage';
import { parseEpoch, toEpochText, toLocalInput, type EpochUnit } from './time-format';

const INITIAL_MOMENT = 1784253139000;
const INITIAL_DATE_TEXT = new Date(INITIAL_MOMENT).toISOString().slice(0, 19);

const ZONES = [
  { id: 'UTC', city: 'UTC', country: 'Universal' },
  { id: 'America/Chicago', city: 'Chicago', country: 'United States' },
  { id: 'Europe/London', city: 'London', country: 'United Kingdom' },
  { id: 'Asia/Tokyo', city: 'Tokyo', country: 'Japan' },
  { id: 'Australia/Sydney', city: 'Sydney', country: 'Australia' },
];

/**
 * The epoch board's state: the moment on the board (live or pinned), its zone
 * and unit, the world clock's cities, recents, the smart jump, and the stored
 * preferences and shared link that seed them.
 */
export function useEpochWorkspace() {
  const [moment, setMoment] = useState(INITIAL_MOMENT);
  const [now, setNow] = useState(INITIAL_MOMENT);
  const [unit, setUnit] = useState<EpochUnit>('seconds');
  const [epochText, setEpochText] = useState(toEpochText(INITIAL_MOMENT, 'seconds'));
  const [dateText, setDateText] = useState(INITIAL_DATE_TEXT);
  const [zone, setZone] = useState('UTC');
  const [live, setLive] = useState(true);
  const [language, setLanguage] = useState<CodeLanguage>('JavaScript');
  const { copied, copy } = useCopied();
  const [mounted, setMounted] = useState(false);
  const [customZones, setCustomZones] = useState<string[]>([]);
  const [recents, setRecents] = useState<number[]>([]);
  const [naturalText, setNaturalText] = useState('');
  const [naturalError, setNaturalError] = useState(false);
  const [hydrated, setHydrated] = useState(false);
  const urlLoaded = useRef(false);
  const prefsDirty = useRef(false);

  const persistZones = useCallback((zones: string[]) => {
    try {
      window.localStorage.setItem(epochKey('epoc-zones'), JSON.stringify(zones));
    } catch {
      // Non-fatal.
    }
  }, []);

  const syncMoment = useCallback(
    (nextMoment: number, nextUnit: EpochUnit = unit) => {
      // A moment no Date can hold would make every formatter on the board throw.
      if (Number.isNaN(new Date(nextMoment).getTime())) return;
      setMoment(nextMoment);
      setEpochText(toEpochText(nextMoment, nextUnit));
      setDateText(toLocalInput(nextMoment));
    },
    [unit],
  );

  useEffect(() => {
    const tick = () => {
      const current = Date.now();
      setNow(current);
      if (live) syncMoment(current);
    };
    tick();
    const timer = window.setInterval(tick, 1000);
    return () => window.clearInterval(timer);
  }, [live, syncMoment]);

  useEffect(() => {
    const loadStoredPreferences = () => {
      setMounted(true);
      const stored = readStoredEpoch((key) => window.localStorage.getItem(key));
      if (stored.unit) {
        setUnit(stored.unit);
        setEpochText(toEpochText(Date.now(), stored.unit));
      }
      if (stored.zone) setZone(stored.zone);
      if (stored.language) setLanguage(stored.language);
      if (stored.customZones) setCustomZones(stored.customZones);
      if (stored.recents) setRecents(stored.recents);
      // State, not a ref: the save effect must skip until the loaded values have
      // actually committed, or it would overwrite storage with defaults first.
      setHydrated(true);
    };
    loadStoredPreferences();
  }, []);

  useEffect(() => {
    if (!hydrated || !prefsDirty.current) return;
    try {
      window.localStorage.setItem(epochKey('epoc-prefs'), JSON.stringify({ unit, zone, language }));
    } catch {
      // Storage full or blocked; preferences just won't persist.
    }
  }, [hydrated, unit, zone, language]);

  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.storageArea !== window.localStorage) return;
      const readFromEvent = (k: string) =>
        k === event.key ? event.newValue : window.localStorage.getItem(k);
      if (event.key === epochKey('epoc-prefs')) {
        prefsDirty.current = false;
        const stored = readStoredEpoch(readFromEvent);
        if (stored.unit) {
          setUnit(stored.unit);
          setEpochText(toEpochText(moment, stored.unit));
        }
        if (stored.zone) setZone(stored.zone);
        if (stored.language) setLanguage(stored.language);
      } else if (event.key === epochKey('epoc-zones')) {
        const stored = readStoredEpoch(readFromEvent);
        setCustomZones(stored.customZones ?? []);
      } else if (event.key === epochKey('epoc-recents')) {
        const stored = readStoredEpoch(readFromEvent);
        setRecents(stored.recents ?? []);
      }
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, [moment]);

  const recordRecent = useCallback((value: number) => {
    setRecents((previous) => {
      const next = [value, ...previous.filter((entry) => Math.abs(entry - value) > 500)].slice(
        0,
        6,
      );
      try {
        window.localStorage.setItem(epochKey('epoc-recents'), JSON.stringify(next));
      } catch {
        // Non-fatal.
      }
      return next;
    });
  }, []);

  useEffect(() => {
    const applySharedLink = () => {
      if (urlLoaded.current) return;
      urlLoaded.current = true;
      const { zone: sharedZone, moment: shared } = sharedEpochLink(window.location.search);
      if (sharedZone) {
        setZone(sharedZone);
        setCustomZones((previous) => {
          if (ZONES.some((entry) => entry.id === sharedZone) || previous.includes(sharedZone))
            return previous;
          const next = [...previous, sharedZone];
          persistZones(next);
          return next;
        });
      }
      if (shared) {
        setLive(false);
        setUnit(shared.unit);
        setMoment(shared.ms);
        setEpochText(toEpochText(shared.ms, shared.unit));
        setDateText(toLocalInput(shared.ms));
        recordRecent(shared.ms);
      }
    };
    applySharedLink();
  }, [recordRecent, persistZones]);

  const changeEpoch = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const value = event.target.value;
      setLive(false);
      setNow(Date.now());
      setEpochText(value);
      const parsed = parseEpoch(value, unit);
      if (parsed !== null) {
        setMoment(parsed);
        setDateText(toLocalInput(parsed));
      }
    },
    [unit],
  );

  const changeDate = useCallback(
    (event: ChangeEvent<HTMLInputElement>) => {
      const value = event.target.value;
      setLive(false);
      setNow(Date.now());
      setDateText(value);
      const parsed = new Date(value).getTime();
      if (!Number.isNaN(parsed)) {
        setMoment(parsed);
        setEpochText(toEpochText(parsed, unit));
      }
    },
    [unit],
  );

  const changeUnit = useCallback(
    (event: ChangeEvent<HTMLSelectElement>) => {
      const nextUnit = event.target.value as EpochUnit;
      prefsDirty.current = true;
      setUnit(nextUnit);
      setEpochText(toEpochText(moment, nextUnit));
    },
    [moment],
  );

  const setCurrent = useCallback(() => {
    const current = Date.now();
    setLive(true);
    setNow(current);
    syncMoment(current);
  }, [syncMoment]);

  const toggleLive = useCallback(() => setLive((value) => !value), []);

  const shiftMoment = useCallback(
    (amount: number) => {
      setLive(false);
      setNow(Date.now());
      syncMoment(moment + amount);
    },
    [moment, syncMoment],
  );

  const setRelativeHours = useCallback(
    (hours: number) => {
      const current = Date.now();
      setLive(false);
      setNow(current);
      syncMoment(current + hours * 3600000);
    },
    [syncMoment],
  );

  const startOfDay = useCallback(() => {
    const start = new Date(moment);
    start.setHours(0, 0, 0, 0);
    setLive(false);
    setNow(Date.now());
    syncMoment(start.getTime());
  }, [moment, syncMoment]);

  const shareMoment = useCallback(() => {
    const url = `${window.location.origin}${window.location.pathname}?${momentSearch(moment, zone)}`;
    copy(url, 'share');
  }, [moment, zone, copy]);

  const changeNaturalText = useCallback((value: string) => {
    setNaturalText(value);
    setNaturalError(false);
  }, []);

  const applyNaturalJump = useCallback(() => {
    const parsed = parseNaturalJump(naturalText, moment);
    if (parsed === null || Number.isNaN(new Date(parsed).getTime())) {
      setNaturalError(true);
      return;
    }
    setLive(false);
    setNow(Date.now());
    syncMoment(parsed);
    recordRecent(parsed);
    setNaturalText('');
    setNaturalError(false);
  }, [naturalText, moment, syncMoment, recordRecent]);

  const restoreRecent = useCallback(
    (value: number) => {
      setLive(false);
      setNow(Date.now());
      syncMoment(value);
    },
    [syncMoment],
  );

  const downloadIcs = useCallback(() => {
    downloadBlob(
      `epoctime-${Math.floor(moment / 1000)}.ics`,
      new Blob([icsForMoment(moment)], { type: 'text/calendar;charset=utf-8' }),
    );
  }, [moment]);

  const addZone = useCallback(
    (event: ChangeEvent<HTMLSelectElement>) => {
      const id = event.target.value;
      event.target.value = '';
      if (!id || !isValidZone(id)) return;
      prefsDirty.current = true;
      setCustomZones((previous) => {
        if (previous.includes(id) || ZONES.some((entry) => entry.id === id)) return previous;
        const next = [...previous, id].slice(-12);
        persistZones(next);
        return next;
      });
      setZone(id);
    },
    [persistZones],
  );

  const removeZone = useCallback(
    (id: string) => {
      prefsDirty.current = true;
      setCustomZones((previous) => {
        const next = previous.filter((entry) => entry !== id);
        persistZones(next);
        return next;
      });
      setZone((current) => (current === id ? 'UTC' : current));
    },
    [persistZones],
  );

  const selectZone = useCallback((next: SetStateAction<string>) => {
    prefsDirty.current = true;
    setZone(next);
  }, []);

  const selectLanguage = useCallback((next: SetStateAction<CodeLanguage>) => {
    prefsDirty.current = true;
    setLanguage(next);
  }, []);

  const allZones = useMemo(() => {
    const list = [
      ...ZONES,
      ...customZones
        .filter((id) => !ZONES.some((entry) => entry.id === id))
        .map((id) => ({ id, city: zoneCity(id), country: 'Custom' })),
    ];
    // Self-heal: if the active zone isn't listed (e.g. restored from prefs
    // without its custom entry), surface it so selects and labels stay coherent.
    if (!list.some((entry) => entry.id === zone) && isValidZone(zone)) {
      list.push({ id: zone, city: zoneCity(zone), country: 'Custom' });
    }
    return list;
  }, [customZones, zone]);

  const zoneOptions = useMemo(() => {
    if (!mounted) return [];
    const taken = new Set(allZones.map((entry) => entry.id));
    return listTimeZones().filter((id) => !taken.has(id));
  }, [mounted, allZones]);

  const copySummary = useCallback(
    () => copy(epochSummary(moment, zone, allZones), 'summary'),
    [moment, zone, allZones, copy],
  );

  const jumpToMoment = useCallback(
    (ms: number) => {
      setLive(false);
      setNow(Date.now());
      syncMoment(ms);
      recordRecent(ms);
    },
    [syncMoment, recordRecent],
  );

  return {
    moment,
    now,
    unit,
    epochText,
    dateText,
    validEpoch: parseEpoch(epochText, unit) !== null,
    iso: new Date(moment).toISOString(),
    zone,
    setZone: selectZone,
    allZones,
    zoneOptions,
    addZone,
    removeZone,
    live,
    toggleLive,
    language,
    setLanguage: selectLanguage,
    copied,
    copy,
    mounted,
    recents,
    recordRecent,
    restoreRecent,
    naturalText,
    naturalError,
    changeNaturalText,
    applyNaturalJump,
    changeEpoch,
    changeDate,
    changeUnit,
    setCurrent,
    shiftMoment,
    setRelativeHours,
    startOfDay,
    shareMoment,
    downloadIcs,
    copySummary,
    jumpToMoment,
  };
}

export type EpochWorkspace = ReturnType<typeof useEpochWorkspace>;
export type ZoneEntry = EpochWorkspace['allZones'][number];
