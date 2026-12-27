import { useEffect, useId, useMemo, useRef, useState } from 'react';
import { CornerDownLeftIcon } from 'lucide-react';
import { focusLost } from '@erp/components/focusRescue';
import { NoMatches, SearchField } from '@erp/components/HubParts';
import { fuzzyScore } from './fuzzy';

export type Command = {
  id: string;
  label: string;
  hint?: string;
  group: string;
  run: () => void;
};

interface PaletteProps {
  onClose: () => void;
  commands: Command[];
}

/**
 * Mounted only while open, so every opening starts with an empty search.
 * Closing returns focus to the control that opened it.
 */
export function CommandPalette({ open, ...props }: PaletteProps & { open: boolean }) {
  return open ? <PaletteDialog {...props} /> : null;
}

const TAB_STOPS = 'input, button:not([role="option"]):not(:disabled)';

function PaletteDialog({ onClose, commands }: PaletteProps) {
  const [query, setQuery] = useState('');
  const [cursor, setCursor] = useState(0);
  const inputRef = useRef<HTMLInputElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const listId = useId();

  useEffect(() => {
    const opener = document.activeElement;
    const frame = requestAnimationFrame(() => inputRef.current?.focus());
    return () => {
      cancelAnimationFrame(frame);
      if (
        focusLost() &&
        opener instanceof HTMLElement &&
        opener !== document.body &&
        opener.isConnected
      )
        opener.focus({ preventScroll: true });
    };
  }, []);

  const results = useMemo(() => {
    if (!query.trim()) return commands;
    return commands
      .map((command) => ({
        command,
        score: fuzzyScore(query, `${command.group} ${command.label}`),
      }))
      .filter((entry): entry is { command: Command; score: number } => entry.score !== null)
      .sort((a, b) => a.score - b.score)
      .map((entry) => entry.command);
  }, [commands, query]);
  const activeIndex = Math.max(0, Math.min(cursor, results.length - 1));

  const search = (next: string) => {
    setQuery(next);
    setCursor(0);
  };

  // Arrow keys + Enter drive the options, so they are not Tab stops: Tab only
  // cycles the search input and the Clear search action (shown when nothing
  // matches), and never reaches whatever sits behind the backdrop. Escape is
  // handled at the window level (capture phase) so it works whatever has focus.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        onClose();
      } else if (event.key === 'Tab') {
        event.preventDefault();
        const stops = Array.from(panelRef.current?.querySelectorAll<HTMLElement>(TAB_STOPS) ?? []);
        const at = stops.findIndex((stop) => stop === document.activeElement);
        const step = event.shiftKey ? -1 : 1;
        const next = at < 0 ? inputRef.current : stops[(at + step + stops.length) % stops.length];
        next?.focus();
      }
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [onClose]);

  const runActive = () => {
    const command = results[activeIndex];
    if (!command) return;
    onClose();
    command.run();
  };

  return (
    <div
      className="erp-backdrop fixed inset-0 z-[var(--z-modal)] grid place-items-start justify-center p-4 pt-[12vh]"
      onClick={onClose}
      role="dialog"
      aria-modal="true"
      aria-label="Command palette"
    >
      <div
        ref={panelRef}
        className="w-full max-w-[440px] overflow-hidden rounded-2xl border border-edge bg-panel shadow-2xl"
        onClick={(event) => event.stopPropagation()}
      >
        <div className="flex items-center gap-2 border-b border-edge px-3 py-2.5">
          <SearchField
            inputRef={inputRef}
            className="flex-1"
            value={query}
            onChange={search}
            onKeyDown={(event) => {
              if (event.key === 'ArrowDown') {
                event.preventDefault();
                setCursor(Math.min(activeIndex + 1, results.length - 1));
              } else if (event.key === 'ArrowUp') {
                event.preventDefault();
                setCursor(Math.max(activeIndex - 1, 0));
              } else if (event.key === 'Enter') {
                event.preventDefault();
                runActive();
              }
              // Escape and Tab are handled by the window-level capture
              // listener above, so every focus state behaves consistently.
            }}
            placeholder="Type a command…"
            label="Search commands"
            role="combobox"
            aria-expanded="true"
            aria-controls={listId}
            aria-autocomplete="list"
            aria-activedescendant={
              results[activeIndex] ? `cmd-${results[activeIndex].id}` : undefined
            }
          />
          <kbd className="shrink-0 rounded-md border border-edge bg-panel2 px-1.5 py-0.5 font-mono text-[12px] font-bold text-ink3">
            esc
          </kbd>
        </div>
        <div
          id={listId}
          className={`max-h-[320px] overflow-y-auto ${results.length ? 'p-1.5' : ''}`}
          role="listbox"
          aria-label="Commands"
        >
          {results.map((command, index) => (
            <button
              tabIndex={0}
              key={command.id}
              id={`cmd-${command.id}`}
              type="button"
              role="option"
              aria-selected={index === activeIndex}
              className={`flex w-full items-center justify-between gap-3 rounded-xl px-3 py-2 text-start text-[12px] transition ${
                index === activeIndex
                  ? 'bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                  : 'text-ink2 hover:bg-panelup'
              }`}
              onMouseEnter={() => setCursor(index)}
              onClick={runActive}
            >
              <span className="min-w-0 truncate">
                <span className="me-2 text-[12px] font-bold uppercase tracking-[.06em] text-ink3">
                  {command.group}
                </span>
                {command.label}
              </span>
              {index === activeIndex ? (
                <CornerDownLeftIcon
                  size={13}
                  aria-hidden="true"
                  className="shrink-0 text-[var(--eh)] rtl:-scale-x-100"
                />
              ) : command.hint ? (
                <span className="shrink-0 text-[12px] text-ink3">{command.hint}</span>
              ) : null}
            </button>
          ))}
        </div>
        {results.length === 0 ? (
          <NoMatches
            query={query}
            title="No matching commands"
            hint="Try another word, or clear the search to see every command."
            clearLabel="Clear search"
            onClear={() => search('')}
            focusAfterClear={inputRef}
            bare
          />
        ) : null}
      </div>
    </div>
  );
}
