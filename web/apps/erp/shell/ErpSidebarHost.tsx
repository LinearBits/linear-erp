import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
} from 'react';
import { X } from 'lucide-react';
import { cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { setUnifiedRailCollapsed } from '@/lib/chrome/unifiedRail';
import { openGlobalSearch } from '@/shell/search/searchEvents';
import { ERP_PATHS } from '@erp/erpPaths';
import { usePageKeys } from '@erp/components/pageKeys';
import { updateErpPrefs, useErpPrefs, withRailWidth } from '@erp/hooks/useErpPrefs';
import { useAutoWorkspaceConnect } from '@erp/hooks/useAutoWorkspaceConnect';
import { ERP_RAIL_EXPANDED_W, useCompactErpRail } from './ErpRailSkeleton';
import { ErpSidebarContent } from './ErpSidebarContent';

// `.erp-app` defines the rail width (`14.5rem` = 232px); the shell-owned PlatformSidebar mounts outside it.
const DEFAULT_RAIL_PX = 232;
const MIN_RAIL_PX = 180;
const MAX_RAIL_PX = 360;
const DRAWER_TRIGGER = '[aria-controls="app-workspace-navigation"]';

function clampRailPx(width: number): number {
  return Math.round(Math.min(MAX_RAIL_PX, Math.max(MIN_RAIL_PX, width)));
}

/**
 * Single persistent platform sidebar mounted by AppFrame across Learn, Jobs,
 * ERP workspaces, and signed-in Home. Clicking "Jump to…" opens the unified `⌘K`
 * Command & Search Palette.
 */
export function ErpSidebarHost({
  mobileOpen = false,
  onCloseMobile,
  learnSection,
  mobileFooter,
  defaultCollapsed = false,
}: {
  readonly mobileOpen?: boolean | undefined;
  readonly onCloseMobile?: (() => void) | undefined;
  readonly learnSection?: ReactNode;
  readonly mobileFooter?: ReactNode;
  /** Immersive pages start collapsed; toggling there never writes the saved pref. */
  readonly defaultCollapsed?: boolean | undefined;
}) {
  useAutoWorkspaceConnect();
  const prefs = useErpPrefs();
  const persistentRailRef = useRef<HTMLElement>(null);
  const compactTablet = useCompactErpRail();
  const railMode = defaultCollapsed ? 'immersive' : compactTablet ? 'tablet' : 'desktop';
  const [override, setOverride] = useState<boolean | null>(null);
  const [overrideFor, setOverrideFor] = useState(railMode);
  const [dragWidth, setDragWidth] = useState<number | null>(null);
  const draggingRef = useRef<{ startX: number; startW: number; dir: number } | null>(null);
  const resizeStatusRef = useRef<HTMLSpanElement>(null);
  if (overrideFor !== railMode) {
    setOverrideFor(railMode);
    setOverride(null);
  }
  const collapsed =
    !mobileOpen && (railMode === 'desktop' ? prefs.railCollapsed : (override ?? true));
  const currentRailPx = dragWidth ?? prefs.railWidth ?? DEFAULT_RAIL_PX;
  const expandedRailStyle = {
    '--erp-rail-w':
      dragWidth !== null || prefs.railWidth !== undefined
        ? `${currentRailPx}px`
        : ERP_RAIL_EXPANDED_W,
  } as CSSProperties;

  const commitRailWidth = (width: number | undefined) => {
    const clamped = width === undefined ? undefined : clampRailPx(width);
    updateErpPrefs((p) => withRailWidth(p, clamped));
    if (resizeStatusRef.current) {
      resizeStatusRef.current.textContent =
        clamped === undefined ? 'Sidebar width reset to default' : `Sidebar width: ${clamped}px`;
    }
  };

  useEffect(() => {
    const onMove = (event: globalThis.MouseEvent) => {
      const drag = draggingRef.current;
      if (!drag) return;
      const next = clampRailPx(drag.startW + (event.clientX - drag.startX) * drag.dir);
      setDragWidth(next);
    };
    const onUp = (event: globalThis.MouseEvent) => {
      const drag = draggingRef.current;
      if (!drag) return;
      draggingRef.current = null;
      const next = clampRailPx(drag.startW + (event.clientX - drag.startX) * drag.dir);
      setDragWidth(null);
      commitRailWidth(next);
    };
    window.addEventListener('mousemove', onMove);
    window.addEventListener('mouseup', onUp);
    return () => {
      window.removeEventListener('mousemove', onMove);
      window.removeEventListener('mouseup', onUp);
    };
  }, []);

  const startResize = (event: MouseEvent<HTMLDivElement>) => {
    event.preventDefault();
    const dir = getComputedStyle(event.currentTarget).direction === 'rtl' ? -1 : 1;
    const width = persistentRailRef.current?.getBoundingClientRect().width || currentRailPx;
    draggingRef.current = { startX: event.clientX, startW: width, dir };
    setDragWidth(clampRailPx(width));
  };

  const onResizeKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const dir = getComputedStyle(event.currentTarget).direction === 'rtl' ? -1 : 1;
    if (event.key === 'ArrowRight') {
      event.preventDefault();
      commitRailWidth(currentRailPx + 12 * dir);
    } else if (event.key === 'ArrowLeft') {
      event.preventDefault();
      commitRailWidth(currentRailPx - 12 * dir);
    } else if (event.key === 'Home') {
      event.preventDefault();
      commitRailWidth(undefined);
    }
  };
  const toggleCollapse = () => {
    if (railMode === 'desktop') updateErpPrefs((p) => ({ ...p, railCollapsed: !p.railCollapsed }));
    else setOverride(!collapsed);
  };
  usePageKeys(
    {
      '[': () => {
        const path = window.location.pathname;
        if (path !== ERP_PATHS.home && !path.startsWith(`${ERP_PATHS.home}/`)) return false;
        toggleCollapse();
        return undefined;
      },
    },
    railMode !== 'desktop' && !mobileOpen,
  );
  useLayoutEffect(() => {
    setUnifiedRailCollapsed(collapsed);
    return () => setUnifiedRailCollapsed(false);
  }, [collapsed]);
  useLayoutEffect(() => {
    const rail = persistentRailRef.current;
    if (!rail) return undefined;
    let railHadFocus = rail.contains(document.activeElement);
    const trackFocus = (event: FocusEvent) => {
      railHadFocus = event.target instanceof Node && rail.contains(event.target);
    };
    document.addEventListener('focusin', trackFocus);
    return () => {
      document.removeEventListener('focusin', trackFocus);
      if (!railHadFocus) return;
      requestAnimationFrame(() => {
        if (rail.isConnected || document.activeElement !== document.body) return;
        document.querySelector<HTMLElement>(DRAWER_TRIGGER)?.focus({ preventScroll: true });
      });
    };
  }, [mobileOpen]);

  if (mobileOpen) {
    return (
      <WorkspaceDrawer onClose={onCloseMobile} footer={mobileFooter}>
        {(close) => (
          <ErpSidebarContent
            collapsed={false}
            onNavigate={close}
            onOpenPalette={() => {
              close();
              openGlobalSearch();
            }}
            learnSection={learnSection}
          />
        )}
      </WorkspaceDrawer>
    );
  }

  return (
    <aside
      ref={persistentRailRef}
      aria-label="Workspace sidebar"
      data-erp-hue="indigo"
      data-erp-persistent-rail=""
      data-suite-jumps={!collapsed && currentRailPx >= 224 ? '' : undefined}
      data-collapsed={collapsed}
      style={collapsed ? undefined : expandedRailStyle}
      className="erp-rail relative z-20 hidden min-h-0 shrink-0 flex-col border-e border-edge md:flex"
    >
      <ErpSidebarContent
        collapsed={collapsed}
        onToggleCollapse={toggleCollapse}
        onOpenPalette={openGlobalSearch}
        learnSection={learnSection}
      />
      {!collapsed && railMode === 'desktop' && (
        <div
          role="separator"
          aria-orientation="vertical"
          aria-label="Resize sidebar"
          aria-valuemin={MIN_RAIL_PX}
          aria-valuemax={MAX_RAIL_PX}
          aria-valuenow={currentRailPx}
          tabIndex={0}
          title="Drag to resize sidebar (double-click to reset)"
          data-dragging={dragWidth !== null ? 'true' : undefined}
          onMouseDown={startResize}
          onDoubleClick={() => commitRailWidth(undefined)}
          onKeyDown={onResizeKeyDown}
          className="erp-rail-resizer focus-visible:ring-2 focus-visible:ring-accent/70 focus-visible:outline-none"
        />
      )}
      <span ref={resizeStatusRef} className="sr-only" aria-live="polite" aria-atomic="true" />
    </aside>
  );
}

function WorkspaceDrawer({
  children,
  onClose,
  footer,
}: {
  readonly children: (close: () => void) => ReactNode;
  readonly onClose?: (() => void) | undefined;
  readonly footer?: ReactNode;
}) {
  const dialogRef = useRef<HTMLDialogElement>(null);
  const closeButtonRef = useRef<HTMLButtonElement>(null);
  const returnFocusRef = useRef<HTMLElement | null>(null);
  const pointerOnBackdrop = useRef(false);

  useLayoutEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return undefined;
    const restoreTarget = document.querySelector<HTMLElement>(DRAWER_TRIGGER);
    returnFocusRef.current =
      restoreTarget ??
      (document.activeElement instanceof HTMLElement ? document.activeElement : null);
    dialog.showModal();
    closeButtonRef.current?.focus({ preventScroll: true });
    return () => {
      if (!dialog.open) return;
      dialog.close();
      requestAnimationFrame(() => {
        const active = document.activeElement;
        const opener = returnFocusRef.current;
        const phone = window.innerWidth < 768;
        if (dialog.open || (active !== document.body && (phone || active !== opener))) return;
        if (phone && opener?.isConnected) {
          opener.focus({ preventScroll: true });
          return;
        }
        const rail = document.querySelector('[data-erp-persistent-rail]');
        const next =
          rail?.querySelector<HTMLElement>('a[aria-current="page"]') ??
          rail?.querySelector<HTMLElement>('a[data-context]') ??
          rail?.querySelector<HTMLElement>('[data-erp-rail-toggle]') ??
          document.getElementById('main-content');
        next?.focus({ preventScroll: true });
      });
    };
  }, []);

  const close = () => {
    if (dialogRef.current?.open) dialogRef.current.close();
    returnFocusRef.current?.focus({ preventScroll: true });
    onClose?.();
  };

  return (
    <dialog
      ref={dialogRef}
      id="app-workspace-navigation"
      aria-label="Workspace navigation"
      aria-modal="true"
      className="erp-rail-dialog"
      onCancel={(event) => {
        event.preventDefault();
        close();
      }}
      onKeyDown={(event) => {
        if (
          event.defaultPrevented ||
          !(event.metaKey || event.ctrlKey) ||
          event.key.toLowerCase() !== 'k'
        )
          return;
        event.preventDefault();
        close();
        openGlobalSearch();
      }}
      onPointerDown={(event) => {
        pointerOnBackdrop.current = event.target === event.currentTarget;
      }}
      onClick={(event) => {
        if (pointerOnBackdrop.current && event.target === event.currentTarget) close();
        pointerOnBackdrop.current = false;
      }}
    >
      <aside
        aria-label="Workspace sidebar"
        data-erp-hue="indigo"
        data-collapsed="false"
        className="erp-rail flex h-full min-h-0 flex-col"
      >
        <div className="erp-rail__drawer-heading flex shrink-0 items-center justify-between gap-2 border-b border-edge">
          <span className="text-sm font-semibold text-ink">Workspace navigation</span>
          <button
            ref={closeButtonRef}
            type="button"
            aria-label="Close navigation menu"
            className={cn(
              focusRing,
              RADIUS_CTRL,
              'grid size-11 shrink-0 place-items-center text-ink2 hover:bg-panel2 hover:text-ink',
            )}
            onClick={close}
          >
            <X aria-hidden="true" className="size-5" />
          </button>
        </div>
        {children(close)}
        {footer && (
          <div className="erp-rail__drawer-footer shrink-0 border-t border-edge">{footer}</div>
        )}
      </aside>
    </dialog>
  );
}
