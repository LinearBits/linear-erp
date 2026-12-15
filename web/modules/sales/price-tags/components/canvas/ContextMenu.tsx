import {
  Fragment,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from 'react';
import { createPortal } from 'react-dom';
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

const EDGE_MARGIN_PX = 8;

let active: ActiveMenu | null = null;
let sequence = 0;
const listeners = new Set<() => void>();

function emit() {
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

export function activeContextMenu(): ActiveMenu | null {
  return active;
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

export function openContextMenu(request: ContextMenuRequest): void {
  if (request.items.length === 0) return;
  sequence += 1;
  const focused =
    typeof document !== 'undefined' && document.activeElement instanceof HTMLElement
      ? document.activeElement
      : null;
  active = {
    ...request,
    key: sequence,
    returnFocus: active ? active.returnFocus : focused,
  };
  emit();
}

export function closeContextMenu(): void {
  if (active === null) return;
  active = null;
  emit();
}

function ContextMenuSurface({ menu }: { menu: ActiveMenu }) {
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
    const closeOutside = (event: Event) => {
      const node = ref.current;
      if (node && event.target instanceof Node && node.contains(event.target)) return;
      closeContextMenu();
    };
    window.addEventListener('pointerdown', closeOutside, true);
    window.addEventListener('wheel', closeOutside, { passive: true });
    window.addEventListener('resize', closeContextMenu);
    window.addEventListener('blur', closeContextMenu);
    return () => {
      window.removeEventListener('pointerdown', closeOutside, true);
      window.removeEventListener('wheel', closeOutside);
      window.removeEventListener('resize', closeContextMenu);
      window.removeEventListener('blur', closeContextMenu);
    };
  }, []);

  useEffect(() => {
    if (activeIndex < 0) return;
    document.getElementById(itemId(activeIndex))?.scrollIntoView({ block: 'nearest' });
    // itemId follows menu.key, and a new menu remounts this surface.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [activeIndex]);

  const run = (item: ContextMenuItem) => {
    if (item.disabled) return;
    closeContextMenu();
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
          closeContextMenu();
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
  const menu = useSyncExternalStore(subscribe, activeContextMenu, activeContextMenu);
  if (!menu || typeof document === 'undefined') return null;
  return createPortal(<ContextMenuSurface key={menu.key} menu={menu} />, studioPortalRoot());
}
