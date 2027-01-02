import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from 'react';
import { Link } from 'react-router-dom';
import { Redo2Icon, Undo2Icon, XIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { invalidateErpResources } from '@erp-platform/api/useErpResource';
import { RuleRefusalContext } from './ruleRefusalContext';
import type { CurrentVersions } from './undoableEdit';

export const MAX_UNDO_ACTIONS = 20;
export const UNDO_TOAST_DURATION_MS = 6000;
/** Past this age the shortcut no longer reaches an edit whose bar is long gone. */
export const UNDO_KEY_MAX_AGE_MS = 60_000;

export interface UndoableErpAction {
  readonly label: string;
  readonly undo: () => Promise<void> | void;
  readonly redo?: (() => Promise<void> | void) | undefined;
  /** Resource cache prefixes to invalidate after undo/redo settles. */
  readonly invalidatePrefixes?: readonly string[] | undefined;
}

interface StoredUndoAction extends UndoableErpAction {
  readonly id: string;
  readonly timestamp: number;
  readonly undone: boolean;
}

export interface ErpUndoContextValue {
  readonly pushUndo: (action: UndoableErpAction) => string;
  readonly triggerUndo: (id?: string) => Promise<void>;
  readonly triggerRedo: (id?: string) => Promise<void>;
  readonly dismissUndo: (id: string) => void;
  readonly activeCount: number;
  /** What `undoableEdit` shares between the edits of this stack. */
  readonly versions?: CurrentVersions | undefined;
}

export interface ErpUndoActionsValue {
  readonly pushUndo: (action: UndoableErpAction) => string;
  /** What `undoableEdit` shares between the edits of this stack. */
  readonly versions?: CurrentVersions | undefined;
}

const NOOP_UNDO_ACTIONS: ErpUndoActionsValue = {
  pushUndo: () => '',
};

const ErpUndoActionsContext = createContext<ErpUndoActionsValue>(NOOP_UNDO_ACTIONS);

const NOOP_UNDO: ErpUndoContextValue = {
  pushUndo: () => '',
  triggerUndo: async () => undefined,
  triggerRedo: async () => undefined,
  dismissUndo: () => undefined,
  activeCount: 0,
};

const ErpUndoContext = createContext<ErpUndoContextValue>(NOOP_UNDO);

function isTypingElement(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  if (target.isContentEditable) return true;
  if (target instanceof HTMLTextAreaElement || target instanceof HTMLSelectElement) return true;
  if (target instanceof HTMLInputElement) {
    return !['checkbox', 'radio', 'button', 'submit', 'reset'].includes(target.type);
  }
  return target.closest('[role="dialog"],[role="alertdialog"]') !== null;
}

/**
 * Workspace-wide undo toast stack (ported from archived linear-erp's
 * `UndoContext`). Reversible ERP actions (board moves, status updates, record
 * edits) push onto this stack to offer a 6-second Undo/Redo bar and `Cmd/Ctrl+Z`.
 */
export function ErpUndoProvider({ children }: { readonly children: ReactNode }) {
  const [stack, setStack] = useState<readonly StoredUndoAction[]>([]);
  const [visibleId, setVisibleId] = useState<string | null>(null);
  const [versions] = useState<CurrentVersions>(() => new Map());
  const [busyId, setBusyId] = useState<string | null>(null);
  const [errorText, setErrorText] = useState<string | null>(null);
  const findRule = useContext(RuleRefusalContext);
  const refusedBy = errorText ? (findRule?.(errorText) ?? null) : null;
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  const scheduleHide = useCallback((id: string) => {
    if (timerRef.current) clearTimeout(timerRef.current);
    timerRef.current = setTimeout(() => {
      setVisibleId((curr) => (curr === id ? null : curr));
    }, UNDO_TOAST_DURATION_MS);
  }, []);

  const showFailure = useCallback(
    (id: string, err: unknown, fallback: string) => {
      const words = err instanceof Error ? err.message : fallback;
      setErrorText(words);
      setVisibleId(id);
      scheduleHide(id);
      // A rule's reason leads to the rule: it stays until it is dismissed.
      if (findRule?.(words) && timerRef.current) clearTimeout(timerRef.current);
    },
    [findRule, scheduleHide],
  );

  const holdBar = () => {
    if (timerRef.current) clearTimeout(timerRef.current);
  };

  useEffect(
    () => () => {
      if (timerRef.current) clearTimeout(timerRef.current);
    },
    [],
  );

  const pushUndo = useCallback(
    (action: UndoableErpAction): string => {
      const id = `undo-${crypto.randomUUID()}`;
      const entry: StoredUndoAction = {
        ...action,
        id,
        timestamp: Date.now(),
        undone: false,
      };
      setErrorText(null);
      setStack((prev) => [entry, ...prev].slice(0, MAX_UNDO_ACTIONS));
      setVisibleId(id);
      scheduleHide(id);
      return id;
    },
    [scheduleHide],
  );

  const dismissUndo = useCallback((id: string) => {
    setVisibleId((curr) => (curr === id ? null : curr));
    setErrorText(null);
  }, []);

  const runInvalidations = (prefixes?: readonly string[]) => {
    for (const prefix of prefixes ?? []) invalidateErpResources(prefix);
  };

  const triggerUndo = useCallback(
    async (id?: string) => {
      const target = id
        ? stack.find((item) => item.id === id && !item.undone)
        : stack.find((item) => !item.undone);
      if (!target || busyId !== null) return;
      setBusyId(target.id);
      setErrorText(null);
      try {
        await target.undo();
        runInvalidations(target.invalidatePrefixes);
        setStack((prev) =>
          prev.map((item) =>
            item.id === target.id ? { ...item, undone: true, timestamp: Date.now() } : item,
          ),
        );
        if (target.redo) {
          setVisibleId(target.id);
          scheduleHide(target.id);
        } else {
          setVisibleId((curr) => (curr === target.id ? null : curr));
        }
      } catch (err) {
        showFailure(target.id, err, 'Could not undo that change.');
      } finally {
        setBusyId(null);
      }
    },
    [stack, busyId, scheduleHide, showFailure],
  );

  const triggerRedo = useCallback(
    async (id?: string) => {
      const target = id
        ? stack.find((item) => item.id === id && item.undone && item.redo)
        : stack.find((item) => item.undone && item.redo);
      if (!target?.redo || busyId !== null) return;
      setBusyId(target.id);
      setErrorText(null);
      try {
        await target.redo();
        runInvalidations(target.invalidatePrefixes);
        setStack((prev) =>
          prev.map((item) =>
            item.id === target.id ? { ...item, undone: false, timestamp: Date.now() } : item,
          ),
        );
        setVisibleId(target.id);
        scheduleHide(target.id);
      } catch (err) {
        showFailure(target.id, err, 'Could not redo that change.');
      } finally {
        setBusyId(null);
      }
    },
    [stack, busyId, scheduleHide, showFailure],
  );

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || isTypingElement(event.target)) return;
      if (!(event.metaKey || event.ctrlKey) || event.altKey) return;
      if (event.key.toLowerCase() !== 'z') return;
      const oldest = Date.now() - UNDO_KEY_MAX_AGE_MS;
      const recent = stack.filter((item) => item.timestamp >= oldest);
      if (event.shiftKey) {
        const target = recent.find((item) => item.undone && item.redo);
        if (!target) return;
        event.preventDefault();
        void triggerRedo(target.id);
      } else {
        const target = recent.find((item) => !item.undone);
        if (!target) return;
        event.preventDefault();
        void triggerUndo(target.id);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [stack, triggerUndo, triggerRedo]);

  const activeItem = visibleId ? (stack.find((item) => item.id === visibleId) ?? null) : null;

  const actionsValue = useMemo<ErpUndoActionsValue>(
    () => ({
      pushUndo,
      versions,
    }),
    [pushUndo, versions],
  );

  const value = useMemo<ErpUndoContextValue>(
    () => ({
      pushUndo,
      triggerUndo,
      triggerRedo,
      dismissUndo,
      activeCount: stack.filter((item) => !item.undone).length,
      versions,
    }),
    [pushUndo, triggerUndo, triggerRedo, dismissUndo, stack, versions],
  );

  return (
    <ErpUndoActionsContext.Provider value={actionsValue}>
      <ErpUndoContext.Provider value={value}>
        {children}
        {activeItem && (
          <div
            role={errorText ? 'alert' : 'status'}
            aria-live={errorText ? 'assertive' : 'polite'}
            data-print="hide"
            onPointerEnter={holdBar}
            onPointerLeave={() => {
              if (!refusedBy) scheduleHide(activeItem.id);
            }}
            onFocus={holdBar}
            onBlur={() => {
              if (!refusedBy) scheduleHide(activeItem.id);
            }}
            className={cn(
              chromeText.xs,
              'erp-undo-bar fixed end-4 bottom-[max(1rem,env(safe-area-inset-bottom))] z-[var(--z-toast)] flex max-w-[min(24rem,calc(100vw-2rem))] items-center gap-2 rounded-[var(--radius)] border border-edge bg-panel px-3 py-2 text-ink shadow-lg',
            )}
          >
            {errorText ? (
              <span className="min-w-0 flex-1 font-medium wrap-anywhere">
                {errorText}
                {refusedBy && (
                  <>
                    {' '}
                    <Link
                      to={refusedBy.to}
                      target={refusedBy.open ? undefined : '_blank'}
                      rel={refusedBy.open ? undefined : 'noopener noreferrer'}
                      title={refusedBy.open ? 'View logic flow' : 'Opens in a new tab'}
                      onClick={(event) => {
                        if (
                          !refusedBy.open ||
                          event.button !== 0 ||
                          event.metaKey ||
                          event.ctrlKey ||
                          event.shiftKey ||
                          event.altKey
                        ) {
                          return;
                        }
                        event.preventDefault();
                        refusedBy.open();
                      }}
                      className={cn(focusRing, 'rounded-sm underline underline-offset-2')}
                    >
                      See the rule
                    </Link>
                  </>
                )}
              </span>
            ) : (
              <span className="min-w-0 flex-1 truncate font-medium">
                {activeItem.undone ? `Undid: ${activeItem.label}` : activeItem.label}
              </span>
            )}
            {!activeItem.undone ? (
              <button
                tabIndex={busyId === activeItem.id ? -1 : 0}
                type="button"
                disabled={busyId === activeItem.id}
                onClick={() => void triggerUndo(activeItem.id)}
                className={cn(
                  focusRing,
                  'inline-flex shrink-0 items-center gap-1 rounded border border-[var(--eh-line)] bg-[var(--eh-soft)] px-2 py-1 font-semibold text-[var(--eh-ink)] hover:bg-[var(--eh-soft-2)] disabled:opacity-50',
                )}
              >
                <Undo2Icon aria-hidden="true" className="size-3.5" />
                {busyId === activeItem.id ? 'Undoing…' : 'Undo'}
              </button>
            ) : activeItem.redo ? (
              <button
                tabIndex={busyId === activeItem.id ? -1 : 0}
                type="button"
                disabled={busyId === activeItem.id}
                onClick={() => void triggerRedo(activeItem.id)}
                className={cn(
                  focusRing,
                  'inline-flex shrink-0 items-center gap-1 rounded border border-[var(--eh-line)] bg-[var(--eh-soft)] px-2 py-1 font-semibold text-[var(--eh-ink)] hover:bg-[var(--eh-soft-2)] disabled:opacity-50',
                )}
              >
                <Redo2Icon aria-hidden="true" className="size-3.5" />
                {busyId === activeItem.id ? 'Redoing…' : 'Redo'}
              </button>
            ) : null}
            <button
              tabIndex={0}
              type="button"
              aria-label="Dismiss undo notice"
              onClick={() => dismissUndo(activeItem.id)}
              className={cn(
                focusRing,
                'grid size-6 shrink-0 place-items-center rounded text-ink3 hover:bg-panel2 hover:text-ink',
              )}
            >
              <XIcon aria-hidden="true" className="size-3.5" />
            </button>
          </div>
        )}
      </ErpUndoContext.Provider>
    </ErpUndoActionsContext.Provider>
  );
}

/** Stable write-only undo context (`pushUndo`, `versions`); does not re-render when the stack changes. */
export function useErpUndoActions(): ErpUndoActionsValue {
  return useContext(ErpUndoActionsContext);
}

/** Accesses the workspace undo stack (safely degrades to a no-op outside `ErpUndoProvider`). */
export function useErpUndo(): ErpUndoContextValue {
  return useContext(ErpUndoContext);
}
