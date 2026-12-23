import {
  Fragment,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from 'react';
import { createPortal } from 'react-dom';
import { createRuntimeToken, type AppRuntime } from '@/lib/runtime/appRuntimeTypes';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import { studioPortalRoot } from '../../lib/portalRoot';
import type { LucideIcon } from 'lucide-react';
import { restoreFocus } from '../../hooks/useModalDialog';
import { placeContextMenu, typeaheadIndex, type MenuPlacement } from './canvasChrome';
import './contextMenu.css';

export interface ContextMenuItem {
  id: string;
  label: string;
  onSelect(): void;
  disabled?: boolean | undefined;
  /** Native tooltip: always give a reason when the item is disabled. */
  title?: string | undefined;
  hint?: string | undefined;
  icon?: LucideIcon | undefined;
  danger?: boolean | undefined;
  dividerBefore?: boolean | undefined;
}

export interface ContextMenuRequest {
  x: number;
  y: number;
  label: string;
  items: ContextMenuItem[];
}

type ActiveMenu = ContextMenuRequest & {
  key: number;
  returnFocus: HTMLElement | null;
};

interface ContextMenuStore {
  active: ActiveMenu | null;
  sequence: number;
  readonly listeners: Set<() => void>;
}

type ContextMenuEventDetail =
  | { readonly action: 'open'; readonly request: ContextMenuRequest }
  | { readonly action: 'close' };

const EDGE_MARGIN_PX = 8;
const CONTEXT_MENU_EVENT = 'erp:pt-context-menu';
const CONTEXT_MENU_TOKEN = createRuntimeToken<ContextMenuStore>('erp:price-tags:context-menu');

function getContextMenuStore(runtime: AppRuntime): ContextMenuStore {
  return runtime.get(CONTEXT_MENU_TOKEN, (rt) => {
    const store: ContextMenuStore = { active: null, sequence: 0, listeners: new Set() };
    rt.onAccountReset(() => {
      if (store.active === null) return;
      store.active = null;
      emit(store);
    });
    return store;
  });
}

function emit(store: ContextMenuStore) {
  for (const listener of store.listeners) listener();
}

export function activeContextMenu(runtime?: AppRuntime): ActiveMenu | null {
  return runtime ? getContextMenuStore(runtime).active : null;
}

/**
 * Where focus goes when a menu closes: back to the opener only if focus went
 * down with the menu. An item that moved focus on purpose, or removed the
 * opener, keeps its outcome.
 */
export function menuFocusTarget(
  focused: Element | null,
  body: Element | null,
  returnFocus: HTMLElement | null,
): HTMLElement | null {
  if (focused !== null && focused !== body) return null;
  return returnFocus?.isConnected ? returnFocus : null;
}

export function openContextMenu(request: ContextMenuRequest, runtime?: AppRuntime): void {
  if (request.items.length === 0) return;
  if (!runtime) {
    if (typeof window !== 'undefined' && typeof CustomEvent === 'function') {
      window.dispatchEvent(
        new CustomEvent<ContextMenuEventDetail>(CONTEXT_MENU_EVENT, {
          detail: { action: 'open', request },
        }),
      );
    }
    return;
  }
  const store = getContextMenuStore(runtime);
  store.sequence += 1;
  const focused =
    typeof document !== 'undefined' && document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null;
  store.active = {
    ...request,
    key: store.sequence,
    returnFocus: store.active ? store.active.returnFocus : focused,
  };
  emit(store);
}

export function closeContextMenu(runtime?: AppRuntime): void {
  if (!runtime) {
    if (typeof window !== 'undefined' && typeof CustomEvent === 'function') {
      window.dispatchEvent(
        new CustomEvent<ContextMenuEventDetail>(CONTEXT_MENU_EVENT, {
          detail: { action: 'close' },
        }),
      );
    }
    return;
  }
  const store = getContextMenuStore(runtime);
  if (store.active === null) return;
  store.active = null;
  emit(store);
}

function ContextMenuSurface({ menu, runtime }: { menu: ActiveMenu; runtime: AppRuntime }) {
  const ref = useRef<HTMLDivElement>(null);
  const [placement, setPlacement] = useState<MenuPlacement>({
    left: menu.x,
    top: menu.y,
    originX: 'left',
    originY: 'top',
  });
  const enabled = menu.items
    .map((item, index) => (item.disabled ? -1 : index))
    .filter((index) => index >= 0);
  const [activeIndex, setActiveIndex] = useState(enabled[0] ?? -1);
  const hasIcons = menu.items.some((item) => item.icon !== undefined);
  const itemId = (index: number) => `context-menu-${menu.key}-${index}`;

  useLayoutEffect(() => {
    const node = ref.current;
    if (!node) return;
    const { width, height } = node.getBoundingClientRect();
    setPlacement(
      placeContextMenu(
        { x: menu.x, y: menu.y },
        { width, height },
        { width: window.innerWidth, height: window.innerHeight },
        EDGE_MARGIN_PX,
      ),
    );
  }, [menu]);

  useEffect(() => {
    ref.current?.focus();
    const { returnFocus } = menu;
    return () =>
      restoreFocus(menuFocusTarget(document.activeElement, document.body, returnFocus), {
        preventScroll: true,
      });
  }, [menu]);

  useEffect(() => {
    const close = () => closeContextMenu(runtime);
    const closeOutside = (event: Event) => {
      const node = ref.current;
      if (node && event.target instanceof Node && node.contains(event.target)) return;
      close();
    };
    window.addEventListener('pointerdown', closeOutside, true);
    window.addEventListener('wheel', closeOutside, { passive: true });
    window.addEventListener('resize', close);
    window.addEventListener('blur', close);
    return () => {
      window.removeEventListener('pointerdown', closeOutside, true);
      window.removeEventListener('wheel', closeOutside);
      window.removeEventListener('resize', close);
      window.removeEventListener('blur', close);
    };
  }, [runtime]);

  useEffect(() => {
    if (activeIndex < 0) return;
    document.getElementById(itemId(activeIndex))?.scrollIntoView({ block: 'nearest' });
    // itemId follows menu.key, and a new menu remounts this surface.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeIndex]);

  const run = (item: ContextMenuItem) => {
    if (item.disabled) return;
    closeContextMenu(runtime);
    item.onSelect();
  };

  const step = (delta: number) => {
    if (enabled.length === 0) return;
    const current = enabled.indexOf(activeIndex);
    const next =
      current < 0
        ? delta > 0
          ? 0
          : enabled.length - 1
        : (current + delta + enabled.length) % enabled.length;
    setActiveIndex(enabled[next]!);
  };

  return (
    <div
      ref={ref}
      className="context-menu nodrag nopan nowheel"
      role="menu"
      aria-label={menu.label}
      aria-activedescendant={activeIndex >= 0 ? itemId(activeIndex) : undefined}
      tabIndex={-1}
      data-origin-x={placement.originX}
      data-origin-y={placement.originY}
      style={{ left: placement.left, top: placement.top }}
      onContextMenu={(event) => event.preventDefault()}
      onKeyDown={(event) => {
        event.stopPropagation();
        if (event.key === 'ArrowDown') {
          event.preventDefault();
          step(1);
        } else if (event.key === 'ArrowUp') {
          event.preventDefault();
          step(-1);
        } else if (event.key === 'Home') {
          event.preventDefault();
          setActiveIndex(enabled[0] ?? -1);
        } else if (event.key === 'End') {
          event.preventDefault();
          setActiveIndex(enabled[enabled.length - 1] ?? -1);
        } else if (event.key === 'Enter' || event.key === ' ') {
          event.preventDefault();
          const item = menu.items[activeIndex];
          if (item) run(item);
        } else if (event.key === 'Escape' || event.key === 'Tab') {
          event.preventDefault();
          closeContextMenu(runtime);
        } else if (event.key.length === 1 && !event.metaKey && !event.ctrlKey && !event.altKey) {
          const match = typeaheadIndex(
            menu.items.map((item) => item.label),
            enabled,
            activeIndex,
            event.key,
          );
          if (match >= 0) {
            event.preventDefault();
            setActiveIndex(match);
          }
        }
      }}
    >
      <div className="context-menu__header" aria-hidden="true">
        {menu.label}
      </div>
      {menu.items.map((item, index) => {
        const Icon = item.icon;
        return (
          <Fragment key={item.id}>
            {item.dividerBefore ? <div className="context-menu__divider" role="separator" /> : null}
            <button
              id={itemId(index)}
              type="button"
              role="menuitem"
              tabIndex={-1}
              title={item.title}
              aria-disabled={item.disabled ?? false}
              className={`context-menu__item${item.danger ? ' is-danger' : ''}${
                item.disabled ? ' is-disabled' : ''
              }${index === activeIndex ? ' is-active' : ''}`}
              onPointerEnter={() => {
                if (!item.disabled) setActiveIndex(index);
              }}
              onClick={() => run(item)}
            >
              {hasIcons ? (
                <span className="context-menu__icon" aria-hidden="true">
                  {Icon ? <Icon size={15} strokeWidth={1.75} /> : null}
                </span>
              ) : null}
              <span className="context-menu__label">{item.label}</span>
              {item.hint ? <kbd className="context-menu__hint">{item.hint}</kbd> : null}
            </button>
          </Fragment>
        );
      })}
    </div>
  );
}

export function ContextMenuHost() {
  const runtime = useAppRuntime();
  const subscribe = useCallback(
    (listener: () => void) => {
      const store = getContextMenuStore(runtime);
      store.listeners.add(listener);
      return () => {
        store.listeners.delete(listener);
      };
    },
    [runtime],
  );
  const getSnapshot = useCallback(() => activeContextMenu(runtime), [runtime]);
  const menu = useSyncExternalStore(subscribe, getSnapshot, getSnapshot);

  useEffect(() => {
    if (typeof window === 'undefined') return undefined;
    const onEvent = (event: Event) => {
      const detail = (event as CustomEvent<ContextMenuEventDetail>).detail;
      if (!detail) return;
      if (detail.action === 'open') openContextMenu(detail.request, runtime);
      else closeContextMenu(runtime);
    };
    window.addEventListener(CONTEXT_MENU_EVENT, onEvent);
    return () => window.removeEventListener(CONTEXT_MENU_EVENT, onEvent);
  }, [runtime]);

  if (!menu || typeof document === 'undefined') return null;
  return createPortal(
    <ContextMenuSurface key={menu.key} menu={menu} runtime={runtime} />,
    studioPortalRoot(),
  );
}
