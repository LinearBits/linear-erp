import { useCallback, useEffect, useRef, useState } from 'react';
import { CalendarPlusIcon, ClipboardListIcon, Link2Icon, Trash2Icon, XIcon } from 'lucide-react';
import { FIELDS, MACROS } from './cron';
import { useFocusRescue } from '@erp/components/focusRescue';
import { useMounted } from './use-mounted';
import { storageKey, syncDevToolsToCloud } from '../shared/storage';

/**
 * The desktop library rail — collapsed by default, opened from the top bar.
 *
 * Everything in it is secondary to the page's 40-second job (paste → read →
 * copy), which is exactly why it lives behind a toggle instead of permanent
 * chrome: saved schedules, recent history, the macro palette, the syntax
 * cheatsheet, the shortcut list, and the export tools.
 *
 * Saved expressions live in localStorage, read once after hydration (the
 * server renders none), written on every change. Corrupt storage degrades to
 * an empty list, never a crash.
 */

const storeKey = () => storageKey('cron.saved');

type Saved = { name: string; expr: string };

function readSaved(): Saved[] {
  try {
    const raw = JSON.parse(window.localStorage.getItem(storeKey()) ?? '[]');
    if (!Array.isArray(raw)) return [];
    return raw
      .filter((x): x is Saved => !!x && typeof x.name === 'string' && typeof x.expr === 'string')
      .slice(0, 24);
  } catch {
    return [];
  }
}

function writeSaved(list: Saved[]) {
  try {
    window.localStorage.setItem(storeKey(), JSON.stringify(list));
    syncDevToolsToCloud();
  } catch {
    /* private mode: the session list still works */
  }
}

// The alias macros add nothing the primary six don't say.
const MACRO_LIST = Object.entries(MACROS).filter(([m]) => m !== '@annually' && m !== '@midnight');

const SHORTCUTS: [string, string][] = [
  ['⌘Z / Ctrl+Z', 'undo the last edit'],
  ['↑ / ↓', 'step the value at the caret'],
  ['Alt+↑ / Alt+↓', 'step by 5'],
  ['Click a column', 'select that field'],
  ['Drag on the grid', 'write the schedule'],
  ['⌘-drag the grid', 'add to the schedule'],
  ['Shift+arrows in grid', 'extend the selection'],
  ['Space / Enter in grid', 'commit the selection'],
];

export type LibrarySidebarProps = {
  open: boolean;
  onClose: () => void;
  expression: string;
  valid: boolean;
  recents: string[];
  canExport: boolean;
  onApply: (expr: string, source: 'saved' | 'recent' | 'macro') => void;
  onShare: () => void;
  onDownloadIcs: () => void;
  onCopyRuns: () => void;
  copyRunsBlocked?: boolean;
  copyRunsBlockedTitle?: string;
};

export default function LibrarySidebar(props: LibrarySidebarProps) {
  const {
    open,
    onClose,
    expression,
    valid,
    recents,
    canExport,
    onApply,
    onShare,
    onDownloadIcs,
    onCopyRuns,
    copyRunsBlocked = false,
    copyRunsBlockedTitle,
  } = props;
  const mounted = useMounted();
  const closeRef = useRef<HTMLButtonElement>(null);
  const nameRef = useRef<HTMLInputElement>(null);
  const savedRef = useRef<HTMLElement>(null);
  useFocusRescue(savedRef, { control: '.library-del', fallback: nameRef });

  const [saved, setSaved] = useState<Saved[]>([]);
  const [loaded, setLoaded] = useState(false);
  // Load-once-after-hydration, same adjust-during-render pattern as the page's
  // hash restore: the server rendered an empty list, so this must not run
  // during the hydration render itself.
  if (mounted && !loaded) {
    setLoaded(true);
    setSaved(readSaved());
  }

  const [name, setName] = useState('');

  useEffect(() => {
    if (open) closeRef.current?.focus();
  }, [open]);

  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.storageArea !== window.localStorage || event.key !== storeKey()) return;
      setSaved(readSaved());
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, []);

  const save = useCallback(() => {
    if (!valid) return;
    const label = name.trim() || expression;
    setSaved((current) => {
      const next = [
        { name: label, expr: expression },
        ...current.filter((s) => s.expr !== expression),
      ].slice(0, 24);
      writeSaved(next);
      return next;
    });
    setName('');
  }, [valid, name, expression]);

  const remove = useCallback((expr: string) => {
    setSaved((current) => {
      const next = current.filter((s) => s.expr !== expr);
      writeSaved(next);
      return next;
    });
  }, []);

  return (
    <aside
      id="library"
      data-print="hide"
      className={`library ${open ? 'is-open' : ''}`}
      aria-label="Library"
      aria-hidden={!open}
      onKeyDown={(e) => {
        if (e.key === 'Escape') onClose();
      }}
    >
      <header className="library-head">
        <h2>Library</h2>
        <button
          ref={closeRef}
          type="button"
          className="icon-btn"
          onClick={onClose}
          tabIndex={open ? 0 : -1}
        >
          <XIcon size={16} aria-hidden="true" />
          <span className="sr-only">Close the library</span>
        </button>
      </header>

      <div className="library-body">
        <section aria-labelledby="lib-tools-h">
          <h3 id="lib-tools-h">Tools</h3>
          <div className="library-tools">
            <button
              type="button"
              className="library-tool"
              onClick={onShare}
              tabIndex={open ? 0 : -1}
            >
              <Link2Icon size={14} aria-hidden="true" /> Copy share link
            </button>
            <button
              type="button"
              className="library-tool"
              onClick={onDownloadIcs}
              disabled={!canExport}
              tabIndex={open ? 0 : -1}
            >
              <CalendarPlusIcon size={14} aria-hidden="true" /> Download .ics of next runs
            </button>
            <button
              type="button"
              className="library-tool"
              onClick={onCopyRuns}
              disabled={!canExport || copyRunsBlocked}
              title={copyRunsBlocked ? copyRunsBlockedTitle : undefined}
              tabIndex={open ? 0 : -1}
            >
              <ClipboardListIcon size={14} aria-hidden="true" /> Copy next runs as text
            </button>
          </div>
        </section>

        <section ref={savedRef} aria-labelledby="lib-saved-h">
          <h3 id="lib-saved-h">Saved</h3>
          <div className="library-save">
            <input
              id="cron-saved-schedule-name"
              name="schedule-name"
              ref={nameRef}
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Name this schedule"
              aria-label="Name for the saved schedule"
              autoComplete="off"
              enterKeyHint="done"
              tabIndex={open ? 0 : -1}
              onKeyDown={(e) => {
                if (e.key === 'Enter') save();
              }}
            />
            <button type="button" onClick={save} disabled={!valid} tabIndex={open ? 0 : -1}>
              Save
            </button>
          </div>
          {saved.length === 0 ? (
            <p className="library-empty">
              Nothing saved yet. Saved schedules can sync to your account.
            </p>
          ) : (
            <ul className="library-list">
              {saved.map((s) => (
                <li key={s.expr} data-row-key={s.expr}>
                  <button
                    type="button"
                    className="library-item"
                    onClick={() => onApply(s.expr, 'saved')}
                    tabIndex={open ? 0 : -1}
                  >
                    <b>{s.name}</b>
                    <code>{s.expr}</code>
                  </button>
                  <button
                    type="button"
                    className="library-del"
                    onClick={() => remove(s.expr)}
                    tabIndex={open ? 0 : -1}
                  >
                    <Trash2Icon size={13} aria-hidden="true" />
                    <span className="sr-only">Delete {s.name}</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </section>

        <section aria-labelledby="lib-recent-h">
          <h3 id="lib-recent-h">Recent</h3>
          {recents.length === 0 ? (
            <p className="library-empty">Valid schedules you type appear here.</p>
          ) : (
            <ul className="library-list">
              {recents.map((expr) => (
                <li key={expr}>
                  <button
                    type="button"
                    className="library-item"
                    onClick={() => onApply(expr, 'recent')}
                    tabIndex={open ? 0 : -1}
                  >
                    <code>{expr}</code>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </section>

        <section aria-labelledby="lib-macros-h">
          <h3 id="lib-macros-h">Macros</h3>
          <ul className="library-list">
            {MACRO_LIST.map(([macro, expansion]) => (
              <li key={macro}>
                <button
                  type="button"
                  className="library-item"
                  onClick={() => onApply(macro, 'macro')}
                  tabIndex={open ? 0 : -1}
                >
                  <code>{macro}</code>
                  <span>{expansion ?? 'when the daemon starts'}</span>
                </button>
              </li>
            ))}
          </ul>
        </section>

        <section aria-labelledby="lib-syntax-h">
          <h3 id="lib-syntax-h">Syntax</h3>
          <dl className="library-syntax">
            {FIELDS.map((f) => (
              <div key={f.id}>
                <dt>{f.slot}</dt>
                <dd>
                  {f.min}–{f.max}
                  {f.id === 'month' ? ' · JAN–DEC' : f.id === 'dow' ? ' · SUN–SAT · 7 = SUN' : ''}
                </dd>
              </div>
            ))}
            <div>
              <dt>OPERATORS</dt>
              <dd>* any · , list · - range · / step</dd>
            </div>
          </dl>
        </section>

        <section aria-labelledby="lib-keys-h">
          <h3 id="lib-keys-h">Shortcuts</h3>
          <dl className="library-syntax">
            {SHORTCUTS.map(([keys, does]) => (
              <div key={keys}>
                <dt>{keys}</dt>
                <dd>{does}</dd>
              </div>
            ))}
          </dl>
        </section>
      </div>
    </aside>
  );
}
