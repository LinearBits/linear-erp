import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import {
  ChevronLeftIcon,
  DownloadIcon,
  RefreshCwIcon,
  Settings2Icon,
  UploadIcon,
  type LucideIcon,
} from 'lucide-react';
import { ConfirmDialog } from '@linearbits/sdk/ui';
import { PanelBoundary } from '@erp/components/PanelBoundary';
import { countOf } from '@erp/kit/format';
import { downloadBlob } from '@/lib/utils/downloadBlob';
import { removeStoredKey, syncDevToolsToCloud, writeStoredJson } from './storage';

export interface SidebarPanelDescriptor<PanelId extends string = string> {
  id: PanelId;
  label: string;
  icon: LucideIcon;
}

export interface BackupSectionSpec {
  /** Key in the JSON backup payload (kept compatible with standalone exports). */
  backupKey: string;
  /** Target localStorage key (resolved dynamically if account-scoped). */
  storageKey: string | (() => string);
  /** Returns normalized value to persist, or `undefined` to skip invalid input. */
  sanitize: (value: unknown) => unknown;
}

function resolveStorageKey(storageKey: BackupSectionSpec['storageKey']): string {
  return typeof storageKey === 'function' ? storageKey() : storageKey;
}

const RAIL_BUTTON =
  'grid size-10 place-items-center rounded-xl border transition hover:-translate-y-px';
export const SIDEBAR_FIELD =
  'h-9 w-full min-w-0 rounded-lg border border-edge bg-panel2 px-2.5 text-[12px] outline-none transition focus:border-[var(--eh)]';
const SIDEBAR_BUTTON_SHAPE =
  'inline-flex h-8 items-center justify-center gap-1.5 rounded-lg border bg-panel px-2.5 text-[11px] font-semibold transition hover:-translate-y-px';
export const SIDEBAR_BUTTON = `${SIDEBAR_BUTTON_SHAPE} border-edge text-ink2 hover:border-[var(--eh)] hover:text-[var(--eh-ink)]`;
const SIDEBAR_DANGER_BUTTON = `${SIDEBAR_BUTTON_SHAPE} border-bad/30 text-bad hover:border-bad`;

/**
 * A list row's own remove button (marked `data-remove`, whatever its label's
 * language), where focus lands after the row before it goes (`useFocusRescue`).
 */
export const REMOVE_CONTROL = 'button[data-remove]';

export function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

/**
 * Reads each backup section from localStorage while tolerating corrupt JSON so
 * one damaged key never crashes backup export for the rest of the workspace.
 */
export function buildBackupPayload(
  sections: readonly BackupSectionSpec[],
  now = new Date(),
): Record<string, unknown> {
  const payload: Record<string, unknown> = { exportedAt: now.toISOString() };
  if (typeof window === 'undefined') return payload;
  for (const { backupKey, storageKey } of sections) {
    try {
      const raw = window.localStorage.getItem(resolveStorageKey(storageKey));
      if (raw !== null) {
        payload[backupKey] = JSON.parse(raw) as unknown;
      }
    } catch {
      // Skip corrupt storage entry instead of aborting the whole backup.
    }
  }
  return payload;
}

/**
 * Validates and restores a parsed backup payload into localStorage. Returns the
 * number of sections restored, or `-1` when the input is not a JSON object.
 */
export function restoreBackupPayload(
  rawText: string,
  sections: readonly BackupSectionSpec[],
): number {
  let parsed: unknown;
  try {
    parsed = JSON.parse(rawText);
  } catch {
    return -1;
  }
  if (!isPlainObject(parsed)) return -1;
  let restored = 0;
  for (const { backupKey, storageKey, sanitize } of sections) {
    if (!(backupKey in parsed)) continue;
    const sanitized = sanitize(parsed[backupKey]);
    if (sanitized === undefined) continue;
    writeStoredJson(resolveStorageKey(storageKey), sanitized);
    restored += 1;
  }
  return restored;
}

export function PanelShell({
  title,
  icon: Icon,
  onClose,
  children,
}: {
  title: string;
  icon: LucideIcon;
  onClose: () => void;
  children: ReactNode;
}) {
  return (
    <div className="flex h-full flex-col">
      <div className="flex items-center justify-between border-b border-edge px-4 py-3">
        <h2 className="inline-flex items-center gap-2 text-[13px] font-bold">
          <Icon size={15} /> {title}
        </h2>
        <button
          tabIndex={0}
          className="grid size-7 place-items-center rounded-lg text-ink3 transition hover:bg-panelup hover:text-ink"
          type="button"
          onClick={onClose}
          aria-label="Collapse sidebar"
        >
          <ChevronLeftIcon size={15} />
        </button>
      </div>
      <div className="min-h-0 flex-1 overflow-y-auto p-4">{children}</div>
    </div>
  );
}

export function SidebarFrame<PanelId extends string>({
  panels,
  activePanel,
  onActivePanelChange,
  mounted,
  asideClassName = 'app-sidebar absolute bottom-4 left-3 top-4 z-30 flex max-[620px]:hidden',
  children,
}: {
  panels: readonly SidebarPanelDescriptor<PanelId>[];
  activePanel: PanelId | null;
  onActivePanelChange: (panel: PanelId | null) => void;
  mounted: boolean;
  asideClassName?: string;
  children: ReactNode;
}) {
  return (
    <aside className={asideClassName} aria-label="Sidebar tools">
      <nav className="flex max-h-full flex-col gap-1.5 overflow-y-auto rounded-2xl border border-edge bg-panel/90 p-1.5 shadow-[0_12px_35px_rgba(15,23,42,.12)] backdrop-blur-xl">
        {panels.map(({ id, label, icon: Icon }) => (
          <button
            tabIndex={0}
            key={id}
            type="button"
            className={`${RAIL_BUTTON} ${activePanel === id ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]' : 'border-transparent text-ink3 hover:bg-panelup'}`}
            onClick={() => onActivePanelChange(activePanel === id ? null : id)}
            aria-label={label}
            aria-pressed={activePanel === id}
            title={label}
          >
            <Icon size={17} />
          </button>
        ))}
      </nav>

      {activePanel && mounted && (
        <div className="ms-2 w-[320px] overflow-hidden rounded-2xl border border-edge bg-panel/95 shadow-[0_20px_50px_rgba(15,23,42,.18)] backdrop-blur-xl">
          <PanelBoundary
            what={`the “${panels.find((panel) => panel.id === activePanel)?.label ?? activePanel}” panel`}
            resetKeys={[activePanel]}
            bare
          >
            {children}
          </PanelBoundary>
        </div>
      )}
    </aside>
  );
}

type PendingChange = { readonly kind: 'import'; readonly file: File } | { readonly kind: 'reset' };

export function DataBackupPanel({
  sections,
  downloadPrefix,
  description,
  confirmImportMessage,
  confirmClearMessage,
  invalidBackupMessage,
  onClose,
}: {
  sections: readonly BackupSectionSpec[];
  downloadPrefix: string;
  description: string;
  confirmImportMessage: string;
  confirmClearMessage: string;
  invalidBackupMessage: string;
  onClose: () => void;
}) {
  const [importMessage, setImportMessage] = useState<{
    readonly text: string;
    readonly failed: boolean;
  } | null>(null);
  const [pending, setPending] = useState<PendingChange | null>(null);
  const [busy, setBusy] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const reloadTimer = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(
    () => () => {
      if (reloadTimer.current) clearTimeout(reloadTimer.current);
    },
    [],
  );

  const exportData = useCallback(() => {
    const payload = buildBackupPayload(sections);
    downloadBlob(
      `${downloadPrefix}-${new Date().toISOString().slice(0, 10)}.json`,
      new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' }),
    );
  }, [sections, downloadPrefix]);

  const importData = useCallback(
    (file: File) => {
      setBusy(true);
      const reader = new FileReader();
      reader.onloadend = () => {
        setBusy(false);
        setPending(null);
      };
      reader.onload = () => {
        const restored = restoreBackupPayload(String(reader.result), sections);
        if (restored < 0) {
          setImportMessage({ text: invalidBackupMessage, failed: true });
          return;
        }
        setImportMessage(
          restored > 0
            ? { text: `Restored ${countOf(restored, 'section')} — reloading…`, failed: false }
            : { text: 'No recognized data found in that file.', failed: true },
        );
        if (restored > 0) {
          if (reloadTimer.current) clearTimeout(reloadTimer.current);
          reloadTimer.current = setTimeout(() => window.location.reload(), 900);
        }
      };
      reader.readAsText(file);
    },
    [sections, invalidBackupMessage],
  );

  const clearAllData = useCallback(() => {
    setBusy(true);
    sections.forEach(({ storageKey }) => removeStoredKey(resolveStorageKey(storageKey)));
    // Cloud hydration refills keys that are missing locally, so the cleared
    // state must reach the cloud copy (a debounced write) before the reload.
    syncDevToolsToCloud();
    if (reloadTimer.current) clearTimeout(reloadTimer.current);
    reloadTimer.current = setTimeout(() => window.location.reload(), 900);
  }, [sections]);

  const confirmPending = () => {
    if (!pending) return;
    if (pending.kind === 'import') importData(pending.file);
    else clearAllData();
  };

  return (
    <PanelShell title="Settings & data" icon={Settings2Icon} onClose={onClose}>
      <p className="text-[11px] text-ink3">{description}</p>
      <div className="mt-3 grid gap-1.5">
        <button tabIndex={0} className={SIDEBAR_BUTTON} type="button" onClick={exportData}>
          <DownloadIcon size={13} /> Export backup (.json)
        </button>
        <button
          tabIndex={0}
          className={SIDEBAR_BUTTON}
          type="button"
          onClick={() => fileInputRef.current?.click()}
        >
          <UploadIcon size={13} /> Import backup
        </button>
        <input
          ref={fileInputRef}
          type="file"
          accept="application/json"
          className="hidden"
          onChange={(event) => {
            const file = event.target.files?.[0];
            if (file) setPending({ kind: 'import', file });
            event.target.value = '';
          }}
        />
        <p
          role="status"
          className={`text-[11px] empty:sr-only ${importMessage?.failed ? 'text-bad' : 'text-[var(--eh-ink)]'}`}
        >
          {importMessage?.text}
        </p>
        <button
          tabIndex={0}
          className={SIDEBAR_DANGER_BUTTON}
          type="button"
          onClick={() => setPending({ kind: 'reset' })}
        >
          <RefreshCwIcon size={13} /> Reset all data
        </button>
      </div>
      <ConfirmDialog
        open={pending !== null}
        title={pending?.kind === 'import' ? 'Import this backup?' : 'Reset all data?'}
        body={pending?.kind === 'import' ? confirmImportMessage : confirmClearMessage}
        confirmLabel={pending?.kind === 'import' ? 'Import backup' : 'Reset all data'}
        busyLabel={pending?.kind === 'import' ? 'Importing…' : 'Resetting…'}
        busy={busy}
        onConfirm={confirmPending}
        onClose={() => setPending(null)}
      />
    </PanelShell>
  );
}
