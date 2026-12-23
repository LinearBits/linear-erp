import { useCallback, useEffect, useState } from 'react';
import {
  BookmarkIcon as BookmarkIcon,
  CalculatorIcon,
  DnaIcon,
  FlaskConicalIcon,
  HistoryIcon as HistoryIcon,
  ListChecksIcon,
  Settings2Icon,
} from 'lucide-react';
import {
  hexToken,
  makeId,
  nanoId,
  sanitizeHistory,
  sanitizePins,
  ulid,
  type HistoryEntry,
  type Pin,
  uuidKey,
} from './sidebar-tools';
import { readStoredJson, writeStoredJson } from '../shared/storage';
import { useCopied } from '../shared/useCopied';
import {
  DataBackupPanel,
  SidebarFrame,
  isPlainObject,
  type BackupSectionSpec,
} from '../shared/SidebarShell';
import { NAMESPACES } from './uuid-core';
import { HistoryPanel, PinsPanel } from './IdPanels';
import {
  AltIdsPanel,
  CollisionPanel,
  NamespaceLabPanel,
  ValidatorPanel,
  type AltId,
} from './LabPanels';

export const SIDEBAR_PANELS = [
  { id: 'pins', label: 'Pinned IDs', icon: BookmarkIcon },
  { id: 'validator', label: 'Batch validator', icon: ListChecksIcon },
  { id: 'namespace', label: 'Namespace lab', icon: FlaskConicalIcon },
  { id: 'collision', label: 'Collision odds', icon: CalculatorIcon },
  { id: 'altids', label: 'Beyond UUID', icon: DnaIcon },
  { id: 'history', label: 'Mint history', icon: HistoryIcon },
  { id: 'settings', label: 'Settings & data', icon: Settings2Icon },
] as const;

export type PanelId = (typeof SIDEBAR_PANELS)[number]['id'];

const BACKUP_SECTIONS: readonly BackupSectionSpec[] = [
  {
    backupKey: 'uuid-prefs',
    storageKey: () => uuidKey('uuid-prefs'),
    sanitize: (value) => (isPlainObject(value) ? value : undefined),
  },
  {
    backupKey: 'uuid-pins',
    storageKey: () => uuidKey('uuid-pins'),
    sanitize: sanitizePins,
  },
  {
    backupKey: 'uuid-recents',
    storageKey: () => uuidKey('uuid-recents'),
    sanitize: (value) => (Array.isArray(value) ? value : undefined),
  },
  {
    backupKey: 'uuid-history',
    storageKey: () => uuidKey('uuid-history'),
    sanitize: sanitizeHistory,
  },
];

export function Sidebar({
  current,
  onAdopt,
  history,
  onClearHistory,
  activePanel,
  onActivePanelChange,
}: {
  current: string;
  onAdopt: (uuid: string) => void;
  history: HistoryEntry[];
  onClearHistory: () => void;
  activePanel: PanelId | null;
  onActivePanelChange: (panel: PanelId | null) => void;
}) {
  const [mounted, setMounted] = useState(false);

  const [pins, setPins] = useState<Pin[]>([]);
  const [pinLabel, setPinLabel] = useState('');
  const { copied: sidebarCopied, copy } = useCopied();

  const [batchInput, setBatchInput] = useState('');
  const [labVersion, setLabVersion] = useState<'v3' | 'v5'>('v5');
  const [labNamespace, setLabNamespace] = useState<string>(NAMESPACES[0].uuid);
  const [labNames, setLabNames] = useState('example.com\napi.example.com');
  const [collisionSpace, setCollisionSpace] = useState('v4');
  const [ratePerSecond, setRatePerSecond] = useState('1000');
  const [years, setYears] = useState('10');
  const [altUlid, setAltUlid] = useState('');
  const [altNano, setAltNano] = useState('');
  const [altHex, setAltHex] = useState('');
  const [nanoLength, setNanoLength] = useState(21);
  const [hexBytes, setHexBytes] = useState(32);

  useEffect(() => {
    const hydrateFromStorage = () => {
      setMounted(true);
      setPins(sanitizePins(readStoredJson(uuidKey('uuid-pins'))));
      setAltUlid(ulid());
      setAltNano(nanoId(21));
      setAltHex(hexToken(32));
    };
    hydrateFromStorage();
  }, []);

  // Pins can change in another tab, or get restored via the Settings panel's
  // import flow; re-sync so this tab's in-memory copy never silently
  // diverges from (or clobbers) what's actually on disk.
  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.key !== uuidKey('uuid-pins') || event.storageArea !== window.localStorage) return;
      try {
        setPins(event.newValue ? sanitizePins(JSON.parse(event.newValue)) : []);
      } catch {
        // Ignore malformed writes from elsewhere.
      }
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, []);

  const addPin = useCallback(() => {
    const label = pinLabel.trim() || current;
    setPins((previous) => {
      const next = [{ id: makeId(), label, uuid: current }, ...previous].slice(0, 40);
      writeStoredJson(uuidKey('uuid-pins'), next);
      return next;
    });
    setPinLabel('');
  }, [pinLabel, current]);

  const removePin = useCallback((id: string) => {
    setPins((previous) => {
      const next = previous.filter((entry) => entry.id !== id);
      writeStoredJson(uuidKey('uuid-pins'), next);
      return next;
    });
  }, []);

  const altIds: readonly AltId[] = [
    {
      id: 'ulid',
      title: 'ULID',
      meta: '26 chars · sortable · Crockford base32',
      value: altUlid,
      regenerate: () => setAltUlid(ulid()),
    },
    {
      id: 'nano',
      title: `Nano ID · ${nanoLength}`,
      meta: 'URL-safe · ~126 bits at 21 chars',
      value: altNano,
      regenerate: () => setAltNano(nanoId(nanoLength)),
      length: {
        value: nanoLength,
        min: 8,
        max: 36,
        label: 'Nano ID length',
        onChange: (length) => {
          setNanoLength(length);
          setAltNano(nanoId(length));
        },
      },
    },
    {
      id: 'hex',
      title: `Hex token · ${hexBytes} bytes`,
      meta: 'secrets.token_hex-style',
      value: altHex,
      regenerate: () => setAltHex(hexToken(hexBytes)),
      length: {
        value: hexBytes,
        min: 8,
        max: 64,
        label: 'Hex token bytes',
        onChange: (length) => {
          setHexBytes(length);
          setAltHex(hexToken(length));
        },
      },
    },
  ];

  const close = () => onActivePanelChange(null);

  return (
    <SidebarFrame
      panels={SIDEBAR_PANELS}
      activePanel={activePanel}
      onActivePanelChange={onActivePanelChange}
      mounted={mounted}
    >
      {activePanel === 'pins' && (
        <PinsPanel
          current={current}
          label={pinLabel}
          onLabelChange={setPinLabel}
          onAdd={addPin}
          pins={pins}
          onRemove={removePin}
          onAdopt={onAdopt}
          copied={sidebarCopied}
          onCopy={copy}
          onClose={close}
        />
      )}

      {activePanel === 'validator' && (
        <ValidatorPanel
          input={batchInput}
          onInputChange={setBatchInput}
          copied={sidebarCopied}
          onCopy={copy}
          onClose={close}
        />
      )}

      {activePanel === 'namespace' && (
        <NamespaceLabPanel
          version={labVersion}
          onVersionChange={setLabVersion}
          namespace={labNamespace}
          onNamespaceChange={setLabNamespace}
          names={labNames}
          onNamesChange={setLabNames}
          onAdopt={onAdopt}
          copied={sidebarCopied}
          onCopy={copy}
          onClose={close}
        />
      )}

      {activePanel === 'collision' && (
        <CollisionPanel
          space={collisionSpace}
          onSpaceChange={setCollisionSpace}
          rate={ratePerSecond}
          onRateChange={setRatePerSecond}
          years={years}
          onYearsChange={setYears}
          onClose={close}
        />
      )}

      {activePanel === 'altids' && (
        <AltIdsPanel ids={altIds} copied={sidebarCopied} onCopy={copy} onClose={close} />
      )}

      {activePanel === 'history' && (
        <HistoryPanel
          history={history}
          onClear={onClearHistory}
          onAdopt={onAdopt}
          copied={sidebarCopied}
          onCopy={copy}
          onClose={close}
        />
      )}

      {activePanel === 'settings' && (
        <DataBackupPanel
          sections={BACKUP_SECTIONS}
          downloadPrefix="uuidforge-backup"
          description="Back up every preference, pin, recent, and history entry as one file — or restore from a previous export. Everything runs and stays local."
          confirmImportMessage="It overwrites your current pins, history, recents, and preferences, then reloads the page."
          confirmClearMessage="It deletes every pin, history entry, recent identifier, and preference uuidForge keeps in this browser. This can't be undone."
          invalidBackupMessage="That file isn't a valid uuidForge backup."
          onClose={close}
        />
      )}
    </SidebarFrame>
  );
}
