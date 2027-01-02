import { useCallback, useId, useRef, useState, useSyncExternalStore, type FormEvent } from 'react';
import { BookmarkIcon, CheckIcon, PencilIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, INPUT_CLS } from '@linearbits/sdk/ui';
import {
  accountLocalKey,
  createModuleStateStore,
  readAccountLocalItem,
} from '@/lib/persistence/moduleState';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { currentAccountSession, subscribeAccountSession } from '@/lib/session/accountSession';
import { ErpMenu } from './ErpMenu';

const ERP_VIEWS_CLOUD_EXTENSION = 'erp-prefs';
const ERP_VIEWS_CLOUD_KEY = 'saved-views.v1';
const stateStore = createModuleStateStore(ERP_VIEWS_CLOUD_EXTENSION);

/** A named list view: the list's query string without paging or an open record. */
interface SavedView {
  readonly name: string;
  readonly search: string;
}

type ViewStore = Readonly<Record<string, readonly SavedView[]>>;
const EMPTY_VIEWS: ViewStore = {};

const STORAGE_KEY = 'erp:saved-views:v1';
const MAX_VIEWS = 12;

interface ViewStoreState {
  readonly listeners: Set<() => void>;
  cache: { raw: string | null; value: ViewStore };
  stopCloudHydration: (() => void) | null;
  stopAccountWatch: (() => void) | null;
}

const SAVED_VIEWS_TOKEN = createRuntimeToken<ViewStoreState>('erp:saved-views');

function getStore(runtime: AppRuntime): ViewStoreState {
  return runtime.get(SAVED_VIEWS_TOKEN, (rt) => {
    const state: ViewStoreState = {
      listeners: new Set(),
      cache: { raw: null, value: {} },
      stopCloudHydration: null,
      stopAccountWatch: null,
    };
    rt.onAccountReset(() => {
      state.cache = { raw: null, value: {} };
      notifyAll(state);
    });
    return state;
  });
}

function notifyAll(state: ViewStoreState): void {
  for (const listener of state.listeners) listener();
}

function read(state: ViewStoreState, accountId?: string | null): ViewStore {
  if (typeof localStorage === 'undefined') return EMPTY_VIEWS;
  const raw = readAccountLocalItem(localStorage, STORAGE_KEY, accountId);
  if (raw === state.cache.raw) return state.cache.value;
  let value: ViewStore = {};
  try {
    const parsed: unknown = raw ? JSON.parse(raw) : {};
    if (parsed && typeof parsed === 'object') value = parsed as ViewStore;
  } catch {
    value = {};
  }
  state.cache = { raw, value };
  return value;
}

function write(state: ViewStoreState, change: (store: ViewStore) => ViewStore): boolean {
  const current = read(state);
  const next = change(current);
  if (next === current) return false;
  try {
    localStorage.setItem(accountLocalKey(STORAGE_KEY), JSON.stringify(next));
  } catch {
    return false;
  }
  stateStore.scheduleWrite(ERP_VIEWS_CLOUD_KEY, next);
  notifyAll(state);
  return true;
}

function subscribe(state: ViewStoreState, listener: () => void): () => void {
  state.listeners.add(listener);
  if (!state.stopAccountWatch) {
    state.stopAccountWatch = subscribeAccountSession(() => notifyAll(state));
  }
  if (!state.stopCloudHydration) {
    state.stopCloudHydration = stateStore.hydrate<unknown>(
      ERP_VIEWS_CLOUD_KEY,
      (remote, accountId) => {
        if (!remote || typeof remote !== 'object' || Array.isArray(remote)) return;
        const local = read(state, accountId);
        const merged: Record<string, readonly SavedView[]> = {
          ...(remote as ViewStore),
          ...local,
        };
        const raw = JSON.stringify(merged);
        if (raw === state.cache.raw) return;
        try {
          localStorage.setItem(accountLocalKey(STORAGE_KEY, accountId), raw);
          state.cache = { raw, value: merged };
        } catch {
          return;
        }
        notifyAll(state);
      },
    );
  }
  const onStorage = (event: StorageEvent) => {
    if (event.key === accountLocalKey(STORAGE_KEY)) listener();
  };
  window.addEventListener('storage', onStorage);
  return () => {
    state.listeners.delete(listener);
    window.removeEventListener('storage', onStorage);
    if (state.listeners.size === 0) {
      state.stopCloudHydration?.();
      state.stopCloudHydration = null;
      state.stopAccountWatch?.();
      state.stopAccountWatch = null;
    }
  };
}

const TRANSIENT = new Set(['page', 'record', 'new', 'template']);

/** The part of a list URL worth saving: filters, status, sort, search, layout. */
export function viewSearch(params: URLSearchParams): string {
  const next = new URLSearchParams();
  for (const [key, value] of params) if (!TRANSIENT.has(key)) next.append(key, value);
  next.sort();
  return next.toString();
}

/**
 * Saved views for one list (per browser): name what's on screen, come back
 * to it from the menu. The active view gets a tick.
 */
interface EntityViewsMenuProps {
  readonly surfaceKey: string;
  /** `viewSearch` of the list as shown now. */
  readonly current: string;
  readonly onApply: (search: string) => void;
}

export function EntityViewsMenu(props: EntityViewsMenuProps) {
  const accountEpoch = useSyncExternalStore(
    subscribeAccountSession,
    () => currentAccountSession().identityEpoch,
    () => 0,
  );
  return <ScopedEntityViewsMenu key={`${accountEpoch}:${props.surfaceKey}`} {...props} />;
}

function ScopedEntityViewsMenu({ surfaceKey, current, onApply }: EntityViewsMenuProps) {
  const runtime = useAppRuntime();
  const viewState = getStore(runtime);
  const subscribeViews = useCallback(
    (listener: () => void) => subscribe(viewState, listener),
    [viewState],
  );
  const store = useSyncExternalStore(
    subscribeViews,
    () => read(viewState),
    () => EMPTY_VIEWS,
  );
  const views = store[surfaceKey] ?? [];
  const [name, setName] = useState('');
  const [rename, setRename] = useState<string | null>(null);
  const [removed, setRemoved] = useState<{
    readonly view: SavedView;
    readonly index: number;
  } | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const inputId = useId();
  const renameErrorId = useId();
  const activeView = views.find((v) => v.search === current);
  const trimmed = name.trim();
  const existing = trimmed ? views.find((v) => v.name === trimmed) : undefined;
  const conflict = rename !== null && existing !== undefined && existing.name !== rename;
  const full = rename === null && views.length >= MAX_VIEWS && existing === undefined;
  const restoreConflict = removed ? views.some((view) => view.name === removed.view.name) : false;
  const restoreFull = views.length >= MAX_VIEWS;

  const resetName = () => {
    setName('');
    setRename(null);
  };

  const save = (event: FormEvent, close: () => void) => {
    event.preventDefault();
    if (!trimmed || full || conflict) return;
    const saved = write(viewState, (all) => {
      const currentViews = all[surfaceKey] ?? [];
      if (rename !== null) {
        if (
          !currentViews.some((view) => view.name === rename) ||
          currentViews.some((view) => view.name === trimmed && view.name !== rename)
        ) {
          return all;
        }
        return {
          ...all,
          [surfaceKey]: currentViews.map((view) =>
            view.name === rename ? { ...view, name: trimmed } : view,
          ),
        };
      }
      if (currentViews.some((view) => view.name === trimmed)) {
        return {
          ...all,
          [surfaceKey]: currentViews.map((view) =>
            view.name === trimmed ? { name: trimmed, search: current } : view,
          ),
        };
      }
      if (currentViews.length >= MAX_VIEWS) return all;
      return { ...all, [surfaceKey]: [...currentViews, { name: trimmed, search: current }] };
    });
    if (saved) {
      resetName();
      close();
    }
  };

  const remove = (nameToRemove: string) => {
    const currentViews = read(viewState)[surfaceKey] ?? [];
    const index = currentViews.findIndex((view) => view.name === nameToRemove);
    const view = currentViews[index];
    if (!view) return;
    const deleted = write(viewState, (all) => ({
      ...all,
      [surfaceKey]: (all[surfaceKey] ?? []).filter((entry) => entry.name !== nameToRemove),
    }));
    if (!deleted) return;
    if (rename === nameToRemove) resetName();
    setRemoved({ view, index });
  };

  const restore = () => {
    if (!removed) return;
    const restored = write(viewState, (all) => {
      const currentViews = all[surfaceKey] ?? [];
      if (
        currentViews.length >= MAX_VIEWS ||
        currentViews.some((view) => view.name === removed.view.name)
      ) {
        return all;
      }
      const next = [...currentViews];
      next.splice(removed.index, 0, removed.view);
      return { ...all, [surfaceKey]: next };
    });
    if (restored) {
      inputRef.current?.focus();
      setRemoved(null);
    }
  };

  return (
    <ErpMenu
      label="Saved views"
      icon={<BookmarkIcon aria-hidden="true" className="size-3.5" />}
      text={activeView ? activeView.name : undefined}
    >
      {(close) => (
        <div className="flex w-64 max-w-full flex-col gap-1">
          <p className="heading-meta px-1.5 text-foreground-lighter">Saved views</p>
          {views.length === 0 && (
            <p className={cn(chromeText.xs, 'px-1.5 pb-1 text-ink3')}>
              Filter, sort, or search the list, then save it here to come back in one click.
            </p>
          )}
          <ul className="flex max-h-64 flex-col gap-0.5 overflow-y-auto">
            {views.map((view) => (
              <li key={view.name} className="flex items-center gap-1">
                <button
                  tabIndex={0}
                  type="button"
                  className={cn(
                    chromeText.sm,
                    focusRing,
                    'flex min-w-0 flex-1 items-center gap-2 rounded px-1.5 py-1 text-start text-ink2 transition-colors hover:bg-surface-200 hover:text-ink',
                    view.search === current && 'font-medium text-ink',
                  )}
                  onClick={() => {
                    onApply(view.search);
                    resetName();
                    close();
                  }}
                >
                  <CheckIcon
                    aria-hidden="true"
                    className={cn('size-3.5 shrink-0', view.search !== current && 'invisible')}
                  />
                  <span className="truncate" title={view.name}>
                    {view.name}
                  </span>
                </button>
                <button
                  tabIndex={0}
                  type="button"
                  aria-label={`Rename the view ${view.name}`}
                  className={cn(
                    focusRing,
                    'grid size-7 shrink-0 place-items-center rounded text-ink3 hover:bg-surface-200 hover:text-ink',
                  )}
                  onClick={() => {
                    setRename(view.name);
                    setName(view.name);
                    inputRef.current?.focus();
                    inputRef.current?.select();
                  }}
                >
                  <PencilIcon aria-hidden="true" className="size-3.5" />
                </button>
                <button
                  tabIndex={0}
                  type="button"
                  aria-label={`Delete the view ${view.name}`}
                  className={cn(
                    focusRing,
                    'grid size-7 shrink-0 place-items-center rounded text-ink3 hover:bg-surface-200 hover:text-bad',
                  )}
                  onClick={() => remove(view.name)}
                >
                  <Trash2Icon aria-hidden="true" className="size-3" />
                </button>
              </li>
            ))}
          </ul>
          <form
            className="mt-1 flex items-center gap-1 border-t border-border-muted pt-1.5"
            onSubmit={(event) => save(event, close)}
          >
            <label className="sr-only" htmlFor={inputId}>
              {rename === null ? 'Name this view' : 'Rename this view'}
            </label>
            <input
              id={inputId}
              ref={inputRef}
              value={name}
              maxLength={40}
              placeholder={rename === null ? 'Name this view' : 'Rename this view'}
              aria-invalid={conflict || undefined}
              aria-describedby={conflict ? renameErrorId : undefined}
              onChange={(e) => setName(e.target.value)}
              className={cn(
                INPUT_CLS,
                'shared-text-input h-7 min-w-0 flex-1 border-border-control bg-field text-[0.78rem] hover:border-border-control-hover',
              )}
            />
            <Btn size="xs" variant="primary" type="submit" disabled={!trimmed || full || conflict}>
              {rename !== null ? 'Rename' : existing ? 'Replace' : 'Save'}
            </Btn>
            {rename !== null && (
              <Btn size="xs" variant="quiet" type="button" onClick={resetName}>
                Cancel
              </Btn>
            )}
          </form>
          {full && (
            <p className={cn(chromeText.xs, 'px-1.5 text-ink3')}>
              {MAX_VIEWS} saved views. Delete one to save another.
            </p>
          )}
          {conflict && (
            <p id={renameErrorId} className={cn(chromeText.xs, 'px-1.5 text-bad')}>
              A saved view already uses this name.
            </p>
          )}
          {removed && (
            <div className="flex items-center justify-between gap-2 rounded bg-surface-75 px-2 py-1">
              <p role="status" className={cn(chromeText.xs, 'min-w-0 wrap-anywhere text-ink3')}>
                {restoreConflict
                  ? `The name “${removed.view.name}” is in use.`
                  : restoreFull
                    ? 'The saved view list is full.'
                    : `Removed “${removed.view.name}”.`}
              </p>
              <Btn
                size="xs"
                variant="quiet"
                onClick={restore}
                disabled={restoreConflict || restoreFull}
              >
                Undo
              </Btn>
            </div>
          )}
        </div>
      )}
    </ErpMenu>
  );
}
