import { useCallback, useEffect, useState } from 'react';
import {
  AlarmClockIcon,
  BookmarkIcon as BookmarkIcon,
  CalendarDaysIcon,
  HourglassIcon,
  ListChecksIcon,
  Settings2Icon,
  UsersIcon,
} from 'lucide-react';
import {
  makeId,
  sanitizeBookmarks,
  sanitizeCountdowns,
  type Bookmark,
  type Countdown,
  epochKey,
} from './sidebar-tools';
import { readStoredJson, writeStoredJson } from '../shared/storage';
import { useCopied } from '../shared/useCopied';
import {
  DataBackupPanel,
  SidebarFrame,
  isPlainObject,
  type BackupSectionSpec,
} from '../shared/SidebarShell';
import { AgePanel, BatchPanel, BizDaysPanel, MeetingPanel } from './CalculatorPanels';
import { BookmarksPanel, CountdownPanel } from './MomentPanels';
import type { ZoneEntry } from './useEpochWorkspace';

export const SIDEBAR_PANELS = [
  { id: 'bookmarks', label: 'Bookmarks', icon: BookmarkIcon },
  { id: 'batch', label: 'Batch converter', icon: ListChecksIcon },
  { id: 'meeting', label: 'Meeting planner', icon: UsersIcon },
  { id: 'countdown', label: 'Countdowns & alarms', icon: AlarmClockIcon },
  { id: 'age', label: 'Age & duration', icon: HourglassIcon },
  { id: 'bizdays', label: 'Business days', icon: CalendarDaysIcon },
  { id: 'settings', label: 'Settings & data', icon: Settings2Icon },
] as const;

export type PanelId = (typeof SIDEBAR_PANELS)[number]['id'];

const BACKUP_SECTIONS: readonly BackupSectionSpec[] = [
  {
    backupKey: 'epoc-prefs',
    storageKey: () => epochKey('epoc-prefs'),
    sanitize: (value) => (isPlainObject(value) ? value : undefined),
  },
  {
    backupKey: 'epoc-zones',
    storageKey: () => epochKey('epoc-zones'),
    sanitize: (value) => (Array.isArray(value) ? value : undefined),
  },
  {
    backupKey: 'epoc-recents',
    storageKey: () => epochKey('epoc-recents'),
    sanitize: (value) => (Array.isArray(value) ? value : undefined),
  },
  {
    backupKey: 'epoc-bookmarks',
    storageKey: () => epochKey('epoc-bookmarks'),
    sanitize: sanitizeBookmarks,
  },
  {
    backupKey: 'epoc-countdowns',
    storageKey: () => epochKey('epoc-countdowns'),
    sanitize: sanitizeCountdowns,
  },
];

export function Sidebar({
  moment,
  now,
  zone,
  allZones,
  onJumpTo,
  activePanel,
  onActivePanelChange,
  countdowns,
  onAddCountdown,
  onRemoveCountdown,
  onToggleAlarm,
}: {
  moment: number;
  now: number;
  zone: string;
  allZones: ZoneEntry[];
  onJumpTo: (ms: number) => void;
  countdowns: Countdown[];
  onAddCountdown: (label: string, target: number) => void;
  onRemoveCountdown: (id: string) => void;
  onToggleAlarm: (id: string) => void;
  activePanel: PanelId | null;
  onActivePanelChange: (panel: PanelId | null) => void;
}) {
  const [mounted, setMounted] = useState(false);

  const [bookmarks, setBookmarks] = useState<Bookmark[]>([]);
  const [bookmarkLabel, setBookmarkLabel] = useState('');
  const { copied: sidebarCopied, copy } = useCopied();

  const [batchInput, setBatchInput] = useState('');
  const [plannerZones, setPlannerZones] = useState<string[]>([]);
  const [workStart, setWorkStart] = useState(9);
  const [workEnd, setWorkEnd] = useState(17);
  const [ageFrom, setAgeFrom] = useState('');
  const [ageTo, setAgeTo] = useState('');
  const [bizFrom, setBizFrom] = useState('');
  const [bizTo, setBizTo] = useState('');
  const [countdownLabel, setCountdownLabel] = useState('');
  const [countdownTarget, setCountdownTarget] = useState('');

  useEffect(() => {
    const hydrateFromStorage = () => {
      setMounted(true);
      setBookmarks(sanitizeBookmarks(readStoredJson(epochKey('epoc-bookmarks'))));
    };
    hydrateFromStorage();
  }, []);

  // Bookmarks can change in another tab, or get restored via the Settings
  // panel's import flow; re-sync so this tab's in-memory copy never
  // silently diverges from (or clobbers) what's actually on disk.
  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.key !== epochKey('epoc-bookmarks') || event.storageArea !== window.localStorage)
        return;
      try {
        setBookmarks(event.newValue ? sanitizeBookmarks(JSON.parse(event.newValue)) : []);
      } catch {
        // Ignore malformed writes from elsewhere.
      }
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, []);

  const addBookmark = useCallback(() => {
    const label = bookmarkLabel.trim() || new Date(moment).toISOString();
    setBookmarks((previous) => {
      const next = [{ id: makeId(), label, moment, zone }, ...previous].slice(0, 40);
      writeStoredJson(epochKey('epoc-bookmarks'), next);
      return next;
    });
    setBookmarkLabel('');
  }, [bookmarkLabel, moment, zone]);

  const removeBookmark = useCallback((id: string) => {
    setBookmarks((previous) => {
      const next = previous.filter((entry) => entry.id !== id);
      writeStoredJson(epochKey('epoc-bookmarks'), next);
      return next;
    });
  }, []);

  const addCountdown = useCallback(() => {
    const target = countdownTarget ? new Date(countdownTarget).getTime() : NaN;
    if (Number.isNaN(target)) return;
    onAddCountdown(countdownLabel.trim() || 'Countdown', target);
    setCountdownLabel('');
    setCountdownTarget('');
  }, [countdownLabel, countdownTarget, onAddCountdown]);

  const togglePlannerZone = useCallback((id: string) => {
    setPlannerZones((previous) =>
      previous.includes(id)
        ? previous.filter((entry) => entry !== id)
        : [...previous, id].slice(-4),
    );
  }, []);

  const close = () => onActivePanelChange(null);

  return (
    <SidebarFrame
      panels={SIDEBAR_PANELS}
      activePanel={activePanel}
      onActivePanelChange={onActivePanelChange}
      mounted={mounted}
    >
      {activePanel === 'bookmarks' && (
        <BookmarksPanel
          label={bookmarkLabel}
          onLabelChange={setBookmarkLabel}
          onAdd={addBookmark}
          bookmarks={bookmarks}
          onJumpTo={onJumpTo}
          onRemove={removeBookmark}
          onClose={close}
        />
      )}

      {activePanel === 'batch' && (
        <BatchPanel
          input={batchInput}
          onInputChange={setBatchInput}
          copied={sidebarCopied}
          onCopy={copy}
          onClose={close}
        />
      )}

      {activePanel === 'meeting' && (
        <MeetingPanel
          allZones={allZones}
          picked={plannerZones}
          onToggleZone={togglePlannerZone}
          moment={moment}
          workStart={workStart}
          workEnd={workEnd}
          onWorkStartChange={setWorkStart}
          onWorkEndChange={setWorkEnd}
          onClose={close}
        />
      )}

      {activePanel === 'countdown' && (
        <CountdownPanel
          label={countdownLabel}
          onLabelChange={setCountdownLabel}
          target={countdownTarget}
          onTargetChange={setCountdownTarget}
          onAdd={addCountdown}
          countdowns={countdowns}
          now={now}
          onToggleAlarm={onToggleAlarm}
          onRemove={onRemoveCountdown}
          onClose={close}
        />
      )}

      {activePanel === 'age' && (
        <AgePanel
          from={ageFrom}
          to={ageTo}
          onFromChange={setAgeFrom}
          onToChange={setAgeTo}
          moment={moment}
          now={now}
          onClose={close}
        />
      )}

      {activePanel === 'bizdays' && (
        <BizDaysPanel
          from={bizFrom}
          to={bizTo}
          onFromChange={setBizFrom}
          onToChange={setBizTo}
          onClose={close}
        />
      )}

      {activePanel === 'settings' && (
        <DataBackupPanel
          sections={BACKUP_SECTIONS}
          downloadPrefix="epoctime-backup"
          description="Back up every preference, bookmark, countdown, and custom city as one file — or restore from a previous export."
          confirmImportMessage="It overwrites your current bookmarks, countdowns, custom cities, and preferences, then reloads the page."
          confirmClearMessage="It deletes every bookmark, countdown, custom city, and preference epocTime keeps in this browser. This can't be undone."
          invalidBackupMessage="That file isn't a valid epocTime backup."
          onClose={close}
        />
      )}
    </SidebarFrame>
  );
}
