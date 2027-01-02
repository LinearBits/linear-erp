import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type MouseEvent,
  type ReactNode,
} from 'react';
import { XIcon } from 'lucide-react';
import {
  cn,
  DEFAULT_SIDEBAR_BEHAVIOR,
  focusRing,
  RADIUS_CTRL,
  useHoverExpandSidebar,
  type SidebarBehavior,
} from '@linearbits/sdk/ui';
import { setUnifiedRailCollapsed } from '@/lib/chrome/unifiedRail';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { useAppPathname } from '@/lib/navigation/useAppLocation';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import {
  hasExplicitAppSidebarBehavior,
  setAppSidebarBehavior,
  useAppSidebarBehavior,
} from '@/shell/chrome';
import { openGlobalSearch } from '@/shell/search/searchEvents';
import { ERP_PATHS } from '@erp/erpPaths';
import { usePageKeys } from '@erp/components/pageKeys';
import {
  updateErpPrefs,
  useErpPrefs,
  withRailWidth,
  withSidebarBehavior,
} from '@erp/hooks/useErpPrefs';
import { useAutoWorkspaceConnect } from '@erp/hooks/useAutoWorkspaceConnect';
import { useErpWorkspaces } from '@erp/hooks/useErpWorkspaces';
import { ERP_RAIL_EXPANDED_W, useCompactErpRail } from './ErpRailSkeleton';
import { AppLauncherMenu } from './AppLauncherMenu';
import { ErpMobileCompanyPicker } from './ErpHeaderContext';
import { ErpSidebarContent } from './ErpSidebarContent';

const DEFAULT_RAIL_PX = 216;
const MIN_RAIL_PX = 180;
const MAX_RAIL_PX = 340;
const DRAWER_TRIGGER = '[aria-controls="app-workspace-navigation"]';

function clampRailPx(width: number): number {
  return Math.round(Math.min(MAX_RAIL_PX, Math.max(MIN_RAIL_PX, width)));
}

/**
 * Single persistent platform sidebar mounted by AppFrame across Learn, Jobs,
 * ERP workspaces, and signed-in Home. Supports Supabase-style 3-mode control
 * (`Expanded`, `Collapsed`, `Expand on hover` floating overlay), smart route
 * auto-collapse, and on-demand slide-over drawer mode on phones and Tier 1
 * full-canvas/inner-sidebar views.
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
  /** Immersive / mid-density pages auto-collapse `'open'` to `'expandable'` without mutating the saved pref. */
  readonly defaultCollapsed?: boolean | undefined;
}) {
  const runtime = useAppRuntime();
  useAutoWorkspaceConnect();
  const directory = useErpWorkspaces({ background: true });
  const prefs = useErpPrefs();
  const pathname = useAppPathname();
  const isWorkspacesDirectory =
    pathname === ERP_PATHS.workspaces || pathname.startsWith(`${ERP_PATHS.workspaces}/`);
  const isJobsRoute = pathname === '/jobs' || pathname.startsWith('/jobs/');
  const [appBehavior, setSharedBehavior] = useAppSidebarBehavior();
  const persistentRailRef = useRef<HTMLElement>(null);
  const compactTablet = useCompactErpRail();
  const autoCollapse = defaultCollapsed || compactTablet || isWorkspacesDirectory;
  const [dragWidth, setDragWidth] = useState<number | null>(null);
  const draggingRef = useRef<{ startX: number; startW: number; dir: number } | null>(null);
  const resizeStatusRef = useRef<HTMLSpanElement>(null);
  const [openPopovers, setOpenPopovers] = useState(0);

  // Keep ERP cloud-synced prefs and shared appSidebarPrefs (Settings > Appearance) in lockstep.
  // On initial mount, reconcile any drift from Settings edits made while the rail was unmounted
  // OR parsed `erp.prefs.v1` (`railCollapsed: true -> 'closed'`) migrations before first write.
  const initializedSyncRef = useRef(false);
  const prevAppBehaviorRef = useRef(appBehavior);
  const prevErpBehaviorRef = useRef(prefs.sidebarBehavior);
  useEffect(() => {
    if (!initializedSyncRef.current) {
      initializedSyncRef.current = true;
      if (appBehavior !== prefs.sidebarBehavior) {
        if (hasExplicitAppSidebarBehavior()) {
          prevAppBehaviorRef.current = appBehavior;
          prevErpBehaviorRef.current = appBehavior;
          updateErpPrefs((p) => withSidebarBehavior(p, appBehavior));
        } else {
          prevErpBehaviorRef.current = prefs.sidebarBehavior;
          prevAppBehaviorRef.current = prefs.sidebarBehavior;
          setAppSidebarBehavior(prefs.sidebarBehavior);
        }
        return;
      }
    }
    if (appBehavior !== prevAppBehaviorRef.current) {
      prevAppBehaviorRef.current = appBehavior;
      prevErpBehaviorRef.current = appBehavior;
      updateErpPrefs((p) => withSidebarBehavior(p, appBehavior));
    } else if (prefs.sidebarBehavior !== prevErpBehaviorRef.current) {
      prevErpBehaviorRef.current = prefs.sidebarBehavior;
      prevAppBehaviorRef.current = prefs.sidebarBehavior;
      setAppSidebarBehavior(prefs.sidebarBehavior);
    }
  }, [appBehavior, prefs.sidebarBehavior]);

  const hasExplicitBehavior = hasExplicitAppSidebarBehavior();
  const behavior: SidebarBehavior = hasExplicitBehavior
    ? appBehavior
    : isJobsRoute && prefs.sidebarBehavior === DEFAULT_SIDEBAR_BEHAVIOR
      ? 'open'
      : prefs.sidebarBehavior;

  const handleChangeBehavior = useCallback(
    (next: SidebarBehavior) => {
      prevAppBehaviorRef.current = next;
      prevErpBehaviorRef.current = next;
      setSharedBehavior(next);
      updateErpPrefs((p) => withSidebarBehavior(p, next));
    },
    [setSharedBehavior],
  );

  const handlePopoverOpenChange = useCallback((isOpen: boolean) => {
    setOpenPopovers((count) => Math.max(0, count + (isOpen ? 1 : -1)));
  }, []);

  const {
    effectiveBehavior,
    isOverlayMode,
    isPinnedOpen,
    isExpanded,
    isHoverExpanded,
    isCollapsed,
    setOverlayOpen,
    pointerHandlers,
  } = useHoverExpandSidebar({
    behavior,
    autoCollapse,
    lockedOpen: openPopovers > 0,
    disabled: mobileOpen,
  });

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

  const toggleShortcut = useCallback(() => {
    if (autoCollapse) {
      if (effectiveBehavior === 'expandable') {
        setOverlayOpen(!isHoverExpanded);
      } else {
        handleChangeBehavior('expandable');
        setOverlayOpen(true);
      }
      return;
    }
    handleChangeBehavior(behavior === 'open' ? 'expandable' : 'open');
  }, [
    autoCollapse,
    behavior,
    effectiveBehavior,
    handleChangeBehavior,
    isHoverExpanded,
    setOverlayOpen,
  ]);

  usePageKeys(
    {
      '[': () => {
        toggleShortcut();
        return undefined;
      },
    },
    !mobileOpen,
  );

  useLayoutEffect(() => {
    setUnifiedRailCollapsed(!mobileOpen && isCollapsed, runtime);
    return () => setUnifiedRailCollapsed(false, runtime);
  }, [isCollapsed, mobileOpen, runtime]);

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
    const isErpWorkspaceRoute =
      !isWorkspacesDirectory &&
      (pathname === ERP_PATHS.home || pathname.startsWith(`${ERP_PATHS.home}/`));
    return (
      <WorkspaceDrawer
        onClose={onCloseMobile}
        footer={mobileFooter}
        showCompanyPicker={isErpWorkspaceRoute}
        canLaunchPlatformAdmin={directory.data?.canLaunchPlatformAdmin === true}
      >
        {(close) => (
          <ErpSidebarContent
            collapsed={false}
            showUtilityControls={false}
            onNavigate={close}
            learnSection={learnSection}
          />
        )}
      </WorkspaceDrawer>
    );
  }

  return (
    <div
      data-erp-rail-slot=""
      data-behavior={effectiveBehavior}
      data-overlay={isOverlayMode ? 'true' : 'false'}
      data-expanded={isExpanded ? 'true' : 'false'}
      style={isPinnedOpen ? expandedRailStyle : undefined}
      className="erp-rail-slot relative hidden min-h-0 shrink-0 md:block"
    >
      <aside
        ref={persistentRailRef}
        aria-label="Workspace sidebar"
        data-erp-hue="indigo"
        data-erp-persistent-rail=""
        data-behavior={effectiveBehavior}
        data-overlay={isOverlayMode ? 'true' : 'false'}
        data-hover-expanded={isHoverExpanded ? 'true' : 'false'}
        data-collapsed={isCollapsed}
        style={isExpanded ? expandedRailStyle : undefined}
        className="erp-rail flex h-full min-h-0 flex-col border-e border-border-default bg-dash-sidebar"
        {...pointerHandlers}
      >
        <ErpSidebarContent
          collapsed={isCollapsed}
          showTooltips={isCollapsed && !isOverlayMode}
          showUtilityControls={false}
          sidebarBehavior={behavior}
          autoCollapsed={autoCollapse}
          onChangeBehavior={handleChangeBehavior}
          onPopoverOpenChange={handlePopoverOpenChange}
          learnSection={learnSection}
        />
        {isPinnedOpen && (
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
    </div>
  );
}

function WorkspaceDrawer({
  children,
  onClose,
  footer,
  showCompanyPicker = false,
  canLaunchPlatformAdmin = false,
}: {
  readonly children: (close: () => void) => ReactNode;
  readonly onClose?: (() => void) | undefined;
  readonly footer?: ReactNode;
  readonly showCompanyPicker?: boolean | undefined;
  readonly canLaunchPlatformAdmin?: boolean | undefined;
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
        if (opener?.isConnected) {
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
        className="erp-rail flex h-full min-h-0 flex-col bg-dash-sidebar"
      >
        <div className="erp-rail__drawer-heading flex shrink-0 items-center justify-between gap-2 border-b border-border-default">
          <div className="flex min-w-0 items-center gap-1.5">
            <AppLauncherMenu
              canLaunchPlatformAdmin={canLaunchPlatformAdmin}
              onOpen={(href) => {
                close();
                navigateToAppUrl(href);
              }}
            />
            <span className="truncate text-sm font-semibold text-ink">Workspace navigation</span>
          </div>
          <button
            tabIndex={0}
            ref={closeButtonRef}
            type="button"
            aria-label="Close navigation menu"
            className={cn(
              focusRing,
              RADIUS_CTRL,
              'grid size-11 shrink-0 place-items-center text-ink2 hover:bg-surface-200 hover:text-ink',
            )}
            onClick={close}
          >
            <XIcon aria-hidden="true" className="size-5" />
          </button>
        </div>
        {showCompanyPicker ? (
          <div className="shrink-0 border-b border-border-default pt-2">
            <ErpMobileCompanyPicker onSelected={close} />
          </div>
        ) : null}
        {children(close)}
        {footer && (
          <div className="erp-rail__drawer-footer shrink-0 border-t border-border-default">
            {footer}
          </div>
        )}
      </aside>
    </dialog>
  );
}
