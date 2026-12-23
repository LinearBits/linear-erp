import { useRef, useState } from 'react';
import {
  BookmarkIcon as BookmarkIcon,
  CheckIcon,
  CopyIcon,
  HistoryIcon as HistoryIcon,
  PlusIcon,
  Trash2Icon,
} from 'lucide-react';
import { ConfirmDialog } from '@linearbits/sdk/ui';
import { focusLanding, useFocusRescue } from '@erp/components/focusRescue';
import { Timestamp } from '@erp/components/Timestamp';
import { countOf } from '@erp/kit/format';
import {
  PanelShell,
  REMOVE_CONTROL,
  SIDEBAR_BUTTON,
  SIDEBAR_FIELD as FIELD,
} from '../shared/SidebarShell';
import type { HistoryEntry, Pin } from './sidebar-tools';

const ROW =
  'group flex items-center justify-between gap-2 rounded-lg border border-edge bg-panel2 px-2.5 py-2';
const REVEAL =
  'opacity-0 focus-visible:opacity-100 group-hover:opacity-100 [@media(hover:none)]:opacity-100';

interface ListProps {
  readonly onAdopt: (uuid: string) => void;
  readonly copied: string | null;
  readonly onCopy: (value: string, id: string) => void;
  readonly onClose: () => void;
}

/** Pin the identifier on the board under a label; a pin sends it back to the board. */
export function PinsPanel({
  current,
  label,
  onLabelChange,
  onAdd,
  pins,
  onRemove,
  onAdopt,
  copied,
  onCopy,
  onClose,
}: ListProps & {
  readonly current: string;
  readonly label: string;
  readonly onLabelChange: (label: string) => void;
  readonly onAdd: () => void;
  readonly pins: readonly Pin[];
  readonly onRemove: (id: string) => void;
}) {
  const labelRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  useFocusRescue(listRef, { control: REMOVE_CONTROL, fallback: labelRef });
  return (
    <PanelShell title="Pinned IDs" icon={BookmarkIcon} onClose={onClose}>
      <div className="flex gap-1.5">
        <input
          ref={labelRef}
          className={FIELD}
          value={label}
          onChange={(event) => onLabelChange(event.target.value)}
          placeholder="Label this identifier…"
          aria-label="Pin label"
          autoComplete="off"
          enterKeyHint="done"
          onKeyDown={(event) => event.key === 'Enter' && onAdd()}
        />
        <button tabIndex={0} className={SIDEBAR_BUTTON} type="button" onClick={onAdd}>
          <PlusIcon size={13} /> Pin
        </button>
      </div>
      <p className="mt-2 truncate font-mono text-[10px] text-ink3" title={current}>
        Pinning: {current}
      </p>
      <ul ref={listRef} className="mt-3 grid gap-1.5">
        {pins.length === 0 && (
          <li className="text-[12px] text-ink3">No pins yet — pin the current identifier above.</li>
        )}
        {pins.map((entry) => (
          <li key={entry.id} data-row-key={entry.id} className={ROW}>
            <button
              tabIndex={0}
              className="min-w-0 flex-1 text-start"
              type="button"
              onClick={() => {
                onAdopt(entry.uuid);
              }}
            >
              <strong className="block truncate text-[12px] font-bold">{entry.label}</strong>
              <small className="block truncate font-mono text-[10px] text-ink3">{entry.uuid}</small>
            </button>
            <div className="flex shrink-0 items-center gap-1">
              <button
                tabIndex={0}
                className="grid size-6 place-items-center rounded-md text-ink3 transition hover:text-[var(--eh-ink)]"
                type="button"
                onClick={() => onCopy(entry.uuid, `pin-${entry.id}`)}
                aria-label={`Copy ${entry.label}`}
              >
                {copied === `pin-${entry.id}` ? <CheckIcon size={13} /> : <CopyIcon size={13} />}
              </button>
              <button
                tabIndex={0}
                className={`grid size-6 place-items-center rounded-md text-ink3 transition hover:text-bad ${REVEAL}`}
                type="button"
                onClick={() => onRemove(entry.id)}
                aria-label={`Remove ${entry.label}`}
                data-remove
              >
                <Trash2Icon size={13} />
              </button>
            </div>
          </li>
        ))}
      </ul>
    </PanelShell>
  );
}

/** Every mint and paste in this browser, newest first; clearing it asks first. */
export function HistoryPanel({
  history,
  onClear,
  onAdopt,
  copied,
  onCopy,
  onClose,
}: ListProps & {
  readonly history: readonly HistoryEntry[];
  readonly onClear: () => void;
}) {
  const [confirmClear, setConfirmClear] = useState(false);
  const keptRef = useRef<HTMLSpanElement>(null);
  return (
    <PanelShell title="Mint history" icon={HistoryIcon} onClose={onClose}>
      <div className="flex items-center justify-between">
        <span
          ref={keptRef}
          tabIndex={-1}
          className="text-[10px] text-ink3 outline-none"
          onFocus={(event) => focusLanding(event.currentTarget, { preventScroll: true })}
        >
          {history.length} of 100 kept
        </span>
        <button
          tabIndex={!history.length ? -1 : 0}
          className={SIDEBAR_BUTTON}
          type="button"
          onClick={() => setConfirmClear(true)}
          disabled={!history.length}
        >
          <Trash2Icon size={13} /> Clear
        </button>
      </div>
      <ConfirmDialog
        open={confirmClear}
        title="Clear mint history?"
        body={`This removes ${countOf(history.length, 'identifier')} from this browser's mint history. Pins stay. It can't be undone.`}
        confirmLabel="Clear history"
        restoreFocusTo={keptRef}
        onConfirm={() => {
          onClear();
          setConfirmClear(false);
        }}
        onClose={() => setConfirmClear(false)}
      />
      <ul className="mt-3 grid gap-1.5">
        {history.length === 0 && (
          <li className="text-[12px] text-ink3">
            Nothing minted yet — every mint and paste lands here.
          </li>
        )}
        {history.map((entry) => (
          <li key={entry.id} className={ROW}>
            <button
              tabIndex={0}
              className="min-w-0 flex-1 text-start"
              type="button"
              onClick={() => {
                onAdopt(entry.uuid);
              }}
            >
              <strong className="block truncate font-mono text-[11px] font-bold tabular-nums">
                {entry.uuid}
              </strong>
              <small className="block truncate text-[10px] text-ink3">
                {entry.version} · <Timestamp value={entry.at} show="time" seconds />
              </small>
            </button>
            <button
              tabIndex={0}
              className={`grid size-6 shrink-0 place-items-center rounded-md text-ink3 transition hover:text-[var(--eh-ink)] ${REVEAL}`}
              type="button"
              onClick={() => onCopy(entry.uuid, `history-${entry.id}`)}
              aria-label="Copy this identifier"
            >
              {copied === `history-${entry.id}` ? <CheckIcon size={13} /> : <CopyIcon size={13} />}
            </button>
          </li>
        ))}
      </ul>
    </PanelShell>
  );
}
