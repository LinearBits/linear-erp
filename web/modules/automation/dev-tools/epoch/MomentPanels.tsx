import { useRef } from 'react';
import {
  AlarmClockIcon,
  BellIcon,
  BellOffIcon,
  BookmarkIcon,
  PlusIcon,
  Trash2Icon,
} from 'lucide-react';
import { useFocusRescue } from '@erp/components/focusRescue';
import {
  PanelShell,
  REMOVE_CONTROL,
  SIDEBAR_BUTTON,
  SIDEBAR_FIELD as FIELD,
} from '../shared/SidebarShell';
import type { Bookmark, Countdown } from './sidebar-tools';

const REMOVE_REVEAL =
  'place-items-center rounded-md text-ink3 opacity-0 transition hover:text-bad focus-visible:opacity-100 group-hover:opacity-100 [@media(hover:none)]:opacity-100';

/** Pin the current moment under a label; a bookmark jumps the board back to it. */
export function BookmarksPanel({
  label,
  onLabelChange,
  onAdd,
  bookmarks,
  onJumpTo,
  onRemove,
  onClose,
}: {
  readonly label: string;
  readonly onLabelChange: (label: string) => void;
  readonly onAdd: () => void;
  readonly bookmarks: readonly Bookmark[];
  readonly onJumpTo: (ms: number) => void;
  readonly onRemove: (id: string) => void;
  readonly onClose: () => void;
}) {
  const labelRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  useFocusRescue(listRef, { control: REMOVE_CONTROL, fallback: labelRef });
  return (
    <PanelShell title="Bookmarks" icon={BookmarkIcon} onClose={onClose}>
      <div className="flex gap-1.5">
        <input
          id="epoch-bookmark-label"
          name="epoch-bookmark-label"
          ref={labelRef}
          className={FIELD}
          value={label}
          onChange={(event) => onLabelChange(event.target.value)}
          placeholder="Label this moment…"
          aria-label="Bookmark label"
          autoComplete="off"
          enterKeyHint="done"
          onKeyDown={(event) => event.key === 'Enter' && onAdd()}
        />
        <button tabIndex={0} className={SIDEBAR_BUTTON} type="button" onClick={onAdd}>
          <PlusIcon size={13} /> Pin
        </button>
      </div>
      <ul ref={listRef} className="mt-3 grid gap-1.5">
        {bookmarks.length === 0 && (
          <li className="text-[12px] text-ink3">
            No bookmarks yet — pin the current moment above.
          </li>
        )}
        {bookmarks.map((entry) => (
          <li
            key={entry.id}
            data-row-key={entry.id}
            className="group flex items-center justify-between gap-2 rounded-lg border border-edge bg-panel2 px-2.5 py-2"
          >
            <button
              tabIndex={0}
              className="min-w-0 flex-1 text-start"
              type="button"
              onClick={() => {
                onJumpTo(entry.moment);
              }}
            >
              <strong className="block truncate text-[12px] font-bold">{entry.label}</strong>
              <small className="block truncate text-[12px] text-ink3">
                {new Date(entry.moment).toISOString()}
              </small>
            </button>
            <button
              tabIndex={0}
              className={`grid size-6 shrink-0 ${REMOVE_REVEAL}`}
              type="button"
              onClick={() => onRemove(entry.id)}
              aria-label={`Remove ${entry.label}`}
              data-remove
            >
              <Trash2Icon size={13} />
            </button>
          </li>
        ))}
      </ul>
    </PanelShell>
  );
}

/** Count down to labelled moments; an alarm chimes and notifies when one arrives. */
export function CountdownPanel({
  label,
  onLabelChange,
  target,
  onTargetChange,
  onAdd,
  countdowns,
  now,
  onToggleAlarm,
  onRemove,
  onClose,
}: {
  readonly label: string;
  readonly onLabelChange: (label: string) => void;
  readonly target: string;
  readonly onTargetChange: (target: string) => void;
  readonly onAdd: () => void;
  readonly countdowns: readonly Countdown[];
  readonly now: number;
  readonly onToggleAlarm: (id: string) => void;
  readonly onRemove: (id: string) => void;
  readonly onClose: () => void;
}) {
  const labelRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  useFocusRescue(listRef, { control: REMOVE_CONTROL, fallback: labelRef });
  return (
    <PanelShell title="Countdowns & alarms" icon={AlarmClockIcon} onClose={onClose}>
      <form
        className="grid gap-1.5"
        onSubmit={(event) => {
          event.preventDefault();
          onAdd();
        }}
      >
        <input
          id="epoch-countdown-label"
          name="epoch-countdown-label"
          ref={labelRef}
          className={FIELD}
          value={label}
          onChange={(event) => onLabelChange(event.target.value)}
          placeholder="What are you counting down to?"
          aria-label="Countdown label"
          autoComplete="off"
          enterKeyHint="next"
        />
        <div className="flex gap-1.5">
          <input
            id="epoch-countdown-target"
            name="epoch-countdown-target"
            className={FIELD}
            type="datetime-local"
            aria-label="Countdown target"
            required
            value={target}
            onChange={(event) => onTargetChange(event.target.value)}
          />
          <button tabIndex={0} className={SIDEBAR_BUTTON} type="submit">
            <PlusIcon size={13} /> Add
          </button>
        </div>
      </form>
      <ul ref={listRef} className="mt-3 grid gap-1.5">
        {countdowns.length === 0 && (
          <li className="text-[12px] text-ink3">
            No countdowns yet — pick a moment above and add it.
          </li>
        )}
        {countdowns.map((entry) => {
          const remainingMs = entry.target - now;
          const past = remainingMs <= 0;
          const abs = Math.abs(remainingMs);
          const d = Math.floor(abs / 86400000);
          const h = Math.floor((abs % 86400000) / 3600000);
          const m = Math.floor((abs % 3600000) / 60000);
          return (
            <li
              key={entry.id}
              data-row-key={entry.id}
              className="group rounded-lg border border-edge bg-panel2 px-2.5 py-2"
            >
              <div className="flex items-center justify-between gap-2">
                <strong className="min-w-0 truncate text-[12px] font-bold">{entry.label}</strong>
                <div className="flex shrink-0 items-center gap-1">
                  <button
                    tabIndex={0}
                    className={`grid size-6 place-items-center rounded-md transition ${entry.alarm ? 'text-warn' : 'text-ink3 hover:text-warn'}`}
                    type="button"
                    onClick={() => onToggleAlarm(entry.id)}
                    aria-label={entry.alarm ? 'Disable alarm' : 'Enable alarm'}
                    title={entry.alarm ? 'Alarm on' : 'Alarm off'}
                  >
                    {entry.alarm ? <BellIcon size={13} /> : <BellOffIcon size={13} />}
                  </button>
                  <button
                    tabIndex={0}
                    className={`grid size-6 ${REMOVE_REVEAL}`}
                    type="button"
                    onClick={() => onRemove(entry.id)}
                    aria-label={`Remove ${entry.label}`}
                    data-remove
                  >
                    <Trash2Icon size={13} />
                  </button>
                </div>
              </div>
              <span className="mt-0.5 block font-mono text-[12px] tabular-nums text-[var(--eh-ink)]">
                {past ? 'Arrived — ' : ''}
                {d > 0 ? `${d}d ` : ''}
                {h}h {m}m {past ? 'ago' : 'remaining'}
              </span>
            </li>
          );
        })}
      </ul>
    </PanelShell>
  );
}
