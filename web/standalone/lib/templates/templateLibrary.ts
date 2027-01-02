import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { randomId } from '@linearbits/shared/randomId';
import type { SavedTemplate, TemplateDefinition } from '@linearbits/shared/templates';
import { useToast } from '@linearbits/shared/ui/toast';
import { createModuleStateStore } from '../persistence/moduleState';
import { safeLocalStorage } from '../persistence/safeStorage';
import { createRuntimeToken } from '../runtime/appRuntimeTypes';
import { currentAppRuntime } from '../runtime/currentAppRuntime';
import { currentAccountSession, subscribeAccountSession } from '../session/accountSession';

export type TemplateApp = 'jobs' | 'erp' | 'learn' | 'admin';
export const TEMPLATE_LIMIT = 60;
export const TEMPLATE_FILE_LIMIT = 50;

export interface TemplateLibraryState {
  readonly items: readonly SavedTemplate[];
  readonly removed: Readonly<Record<string, string>>;
  readonly stars: Readonly<Record<string, { readonly v: boolean; readonly at: string }>>;
  readonly used: Readonly<Record<string, string>>;
  readonly answers: Readonly<Record<string, { readonly v: string; readonly at: string }>>;
}

export const EMPTY_TEMPLATE_LIBRARY: TemplateLibraryState = {
  items: [],
  removed: {},
  stars: {},
  used: {},
  answers: {},
};

export interface TemplateInput<TPayload = unknown> extends Omit<
  TemplateDefinition<TPayload>,
  'id'
> {
  readonly id?: string | undefined;
  readonly basedOn?: string | undefined;
}

export interface TemplateLibrary {
  readonly app: TemplateApp;
  readonly surface: string;
  getState(): TemplateLibraryState;
  subscribe(listener: () => void): () => void;
  save<TPayload>(input: TemplateInput<TPayload>): SavedTemplate<TPayload>;
  remove(id: string): () => void;
  setStar(id: string, on: boolean): void;
  markUsed(id: string, answers?: Readonly<Record<string, string | undefined>>): void;
  add(items: readonly TemplateInput[]): readonly SavedTemplate[];
  isUnsynced(): boolean;
  resume(): void;
}

function now(): string {
  return new Date().toISOString();
}

function freeTemplateTitle(title: string, taken: readonly string[]): string {
  const wanted = title.trim() || 'My template';
  const used = new Set(taken.map((item) => item.trim().toLocaleLowerCase()));
  if (!used.has(wanted.toLocaleLowerCase())) return wanted;
  const base = wanted.replace(/ \d+$/, '');
  for (let n = 2; ; n += 1) {
    const next = `${base} ${n}`;
    if (!used.has(next.toLocaleLowerCase())) return next;
  }
}

function normalizeState(raw: unknown): TemplateLibraryState {
  if (!raw || typeof raw !== 'object') return EMPTY_TEMPLATE_LIBRARY;
  const obj = raw as Partial<TemplateLibraryState>;
  return {
    items: Array.isArray(obj.items) ? obj.items : [],
    removed: obj.removed && typeof obj.removed === 'object' ? obj.removed : {},
    stars: obj.stars && typeof obj.stars === 'object' ? obj.stars : {},
    used: obj.used && typeof obj.used === 'object' ? obj.used : {},
    answers: obj.answers && typeof obj.answers === 'object' ? obj.answers : {},
  };
}

function templateStoreId(app: TemplateApp, surface: string): string {
  return surface.startsWith('entity:') ? `templates-${app}-records` : `templates-${app}`;
}

export function createTemplateLibrary(app: TemplateApp, surface: string): TemplateLibrary {
  const listeners = new Set<() => void>();
  const store = createModuleStateStore(templateStoreId(app, surface));
  let loadedFor: string | null = null;
  let state: TemplateLibraryState = EMPTY_TEMPLATE_LIBRARY;
  let unsynced = false;

  const emit = () => {
    for (const listener of [...listeners]) listener();
  };

  const load = (force = false) => {
    const { identity } = currentAccountSession();
    if (!force && loadedFor === identity) return;
    loadedFor = identity;
    state = normalizeState(store.getLocal<unknown>(surface, null));
  };

  const persist = (next: TemplateLibraryState) => {
    state = next;
    try {
      store.setLocal(surface, next);
      if (store.available)
        void store.writeCloud(surface, next).catch(() => {
          unsynced = true;
        });
    } catch {
      unsynced = safeLocalStorage() === null;
    }
    emit();
  };

  return {
    app,
    surface,
    getState() {
      load();
      return state;
    },
    subscribe(listener) {
      load();
      listeners.add(listener);
      const stop = subscribeAccountSession(() => {
        load(true);
        emit();
      });
      return () => {
        listeners.delete(listener);
        stop();
      };
    },
    save<TPayload>(input: TemplateInput<TPayload>) {
      load(true);
      const existing = input.id ? state.items.find((i) => i.id === input.id) : undefined;
      if (!existing && state.items.length >= TEMPLATE_LIMIT) {
        throw new Error(
          `You have ${TEMPLATE_LIMIT} templates here, which is the most. Delete one to add another.`,
        );
      }
      const ts = now();
      const saved: SavedTemplate<TPayload> = {
        ...input,
        id: existing?.id ?? randomId('my-'),
        surface,
        title: freeTemplateTitle(
          input.title,
          state.items.filter((i) => i.id !== existing?.id).map((i) => i.title),
        ),
        createdAt: existing?.createdAt ?? ts,
        updatedAt: ts,
      };
      const items = existing
        ? state.items.map((i) => (i.id === existing.id ? saved : i))
        : [saved, ...state.items];
      persist({ ...state, items });
      return saved;
    },
    remove(id: string) {
      load(true);
      const target = state.items.find((i) => i.id === id);
      if (!target) return () => {};
      const ts = now();
      persist({
        ...state,
        items: state.items.filter((i) => i.id !== id),
        removed: { ...state.removed, [id]: ts },
      });
      return () => {
        load(true);
        persist({
          ...state,
          items: [target, ...state.items.filter((i) => i.id !== id)],
        });
      };
    },
    setStar(id: string, on: boolean) {
      load(true);
      persist({ ...state, stars: { ...state.stars, [id]: { v: on, at: now() } } });
    },
    markUsed(id: string, answers?: Readonly<Record<string, string | undefined>>) {
      load(true);
      const ts = now();
      const nextAnswers = { ...state.answers };
      for (const [k, v] of Object.entries(answers ?? {})) {
        if (v !== undefined) nextAnswers[k] = { v, at: ts };
      }
      persist({
        ...state,
        used: { ...state.used, [id]: ts },
        answers: nextAnswers,
      });
    },
    add(items: readonly TemplateInput[]) {
      return items.map((item) => this.save({ ...item, id: undefined }));
    },
    isUnsynced: () => unsynced,
    resume() {
      if (store.available) void store.writeCloud(surface, state).catch(() => undefined);
    },
  };
}

const LIBRARIES_TOKEN = createRuntimeToken<Map<string, TemplateLibrary>>(
  'standalone/templates/libraries',
);

function librariesMap(): Map<string, TemplateLibrary> {
  return currentAppRuntime().get(LIBRARIES_TOKEN, () => new Map());
}

export function templateLibrary(app: TemplateApp, surface: string): TemplateLibrary {
  const map = librariesMap();
  const key = `${app}:${surface}`;
  const known = map.get(key);
  if (known) return known;
  const made = createTemplateLibrary(app, surface);
  map.set(key, made);
  return made;
}

export function resetTemplateLibrariesForTests(): void {
  librariesMap().clear();
}

export interface TemplateLibraryView<TPayload> {
  readonly templates: readonly TemplateDefinition<TPayload>[];
  readonly saved: readonly SavedTemplate<TPayload>[];
  readonly stars: ReadonlySet<string>;
  readonly recent: readonly string[];
  readonly answers: Readonly<Record<string, string>>;
  readonly library: TemplateLibrary;
}

const NO_BUILT_INS: readonly never[] = [];

export function useTemplateLibrary<TPayload>(
  app: TemplateApp,
  surface: string,
  builtIn: readonly TemplateDefinition<TPayload>[] = NO_BUILT_INS,
  _options: { readonly partial?: boolean } = {},
): TemplateLibraryView<TPayload> {
  const library = templateLibrary(app, surface);
  const subscribe = useCallback((run: () => void) => library.subscribe(run), [library]);
  const state = useSyncExternalStore(subscribe, () => library.getState());
  return useMemo(() => {
    const saved = state.items as readonly SavedTemplate<TPayload>[];
    return {
      templates: [...saved, ...builtIn],
      saved,
      stars: new Set(
        Object.entries(state.stars)
          .filter(([, s]) => s.v)
          .map(([id]) => id),
      ),
      recent: Object.entries(state.used)
        .sort((a, b) => b[1].localeCompare(a[1]))
        .map(([id]) => id),
      answers: Object.fromEntries(Object.entries(state.answers).map(([k, a]) => [k, a.v])),
      library,
    };
  }, [builtIn, library, state]);
}

export function useRankedTemplates<TPayload>(
  view: TemplateLibraryView<TPayload>,
): readonly TemplateDefinition<TPayload>[] {
  const [recent] = useState(view.recent);
  return useMemo(() => {
    const order = new Set([...view.stars, ...recent, ...view.saved.map((item) => item.id)]);
    const place = new Map([...order].map((id, index) => [id, index]));
    const of = (id: string) => place.get(id) ?? order.size;
    return view.templates.toSorted((a, b) => of(a.id) - of(b.id));
  }, [recent, view.saved, view.stars, view.templates]);
}

export function useTemplateGalleryActions<TPayload>(view: TemplateLibraryView<TPayload>) {
  const { push } = useToast();
  return useMemo(
    () => ({
      templates: view.templates,
      savedIds: new Set(view.saved.map((item) => item.id)) as ReadonlySet<string>,
      stars: view.stars,
      recent: view.recent,
      onStar: (template: TemplateDefinition<TPayload>, on: boolean) =>
        view.library.setStar(template.id, on),
      onDuplicate: (template: TemplateDefinition<TPayload>) => {
        const { title, description, category, tags, when, payload, variables, id } = template;
        try {
          const saved = view.library.save({
            title,
            description,
            category,
            tags,
            when,
            payload,
            variables,
            basedOn: id,
          });
          push(`Saved “${saved.title}” to your templates`, 'good');
        } catch (reason) {
          push(reason instanceof Error ? reason.message : 'Could not save the template.', 'bad');
        }
      },
      onDelete: (template: TemplateDefinition<TPayload>) => {
        const undo = view.library.remove(template.id);
        push(`Deleted “${template.title}”`, 'info', { label: 'Undo', onClick: undo });
      },
    }),
    [push, view],
  );
}

const PART_KEY = /\.p\d+$/;

function localTemplateSurfaces(storeId: string): string[] {
  const storage = safeLocalStorage();
  if (!storage) return [];
  const prefix = `linearbits:mod:${storeId}:`;
  const accountId = currentAccountSession().accountId;
  const suffix = accountId ? `@${accountId}` : '';
  const surfaces: string[] = [];
  for (let i = 0; i < storage.length; i += 1) {
    const key = storage.key(i);
    if (!key || !key.startsWith(prefix)) continue;
    const raw = key.slice(prefix.length);
    if (suffix) {
      if (!raw.endsWith(suffix)) continue;
      const surface = raw.slice(0, raw.length - suffix.length);
      if (surface && !surface.includes('@') && !PART_KEY.test(surface)) surfaces.push(surface);
    } else if (!raw.includes('@') && !PART_KEY.test(raw)) {
      surfaces.push(raw);
    }
  }
  return surfaces;
}

export async function listTemplateLibraries(
  only?: TemplateApp,
): Promise<readonly TemplateLibrary[]> {
  const apps: readonly TemplateApp[] = only ? [only] : ['erp', 'jobs', 'learn', 'admin'];
  const found: TemplateLibrary[] = [];
  const seen = new Set<string>();
  for (const lib of librariesMap().values()) {
    if (only && lib.app !== only) continue;
    seen.add(`${lib.app}:${lib.surface}`);
    found.push(lib);
  }
  for (const app of apps) {
    for (const storeId of [templateStoreId(app, ''), templateStoreId(app, 'entity:')]) {
      for (const surface of localTemplateSurfaces(storeId)) {
        const key = `${app}:${surface}`;
        if (seen.has(key)) continue;
        seen.add(key);
        found.push(templateLibrary(app, surface));
      }
    }
  }
  return found;
}

export function useSavedTemplates(app?: TemplateApp) {
  const [libraries, setLibraries] = useState<readonly TemplateLibrary[] | null>(null);
  const live = useRef(true);
  const refresh = useCallback(async () => {
    const found = await listTemplateLibraries(app);
    if (live.current) setLibraries(found);
  }, [app]);
  useEffect(() => {
    live.current = true;
    void refresh();
    return () => {
      live.current = false;
    };
  }, [refresh]);
  const subscribe = useCallback(
    (run: () => void) => {
      const stops = (libraries ?? []).map((library) => library.subscribe(run));
      return () => stops.forEach((stop) => stop());
    },
    [libraries],
  );
  const version = useSyncExternalStore(subscribe, () =>
    (libraries ?? [])
      .map((library) => {
        const { items } = library.getState();
        return `${items.length}:${items[0]?.updatedAt ?? ''}:${library.isUnsynced()}`;
      })
      .join('|'),
  );
  return useMemo(
    () => ({
      saved:
        libraries?.flatMap((library) =>
          library.getState().items.map((template) => ({ library, template })),
        ) ?? null,
      unsynced: (libraries ?? []).some((library) => library.isUnsynced()),
      refresh,
    }),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [libraries, refresh, version],
  );
}
