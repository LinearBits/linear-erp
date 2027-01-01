import {
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
} from 'react';
import { createPortal } from 'react-dom';
import {
  ArrowRightIcon,
  BriefcaseIcon,
  CompassIcon,
  LayersIcon,
  ServerCogIcon,
  ShieldCheckIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { getAdminUrl } from '@/lib/adminUrl';
import { isExtendedFeatureFlagEnabled } from '@/lib/featureFlags';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { productModeForPathname } from '@/lib/navigation/productMode';
import { useAppPathname } from '@/lib/navigation/useAppLocation';
import { useSiteConfig } from '@/platform/config/siteConfigContext';
import { ERP_PATHS } from '@erp/erpPaths';
import { updateErpPrefs, withRecentApp } from '@erp/hooks/useErpPrefs';
import { useErpViewerAccess } from '@erp/hooks/useErpViewerAccess';
import { AppLauncherGrid, isPlainLeftClick } from './AppLauncher';
import { currentLauncherAppId, useLauncherApps } from './launcherApps';

const PANEL_WIDTH = 416;
const PANEL_MAX_HEIGHT = 592;
const PANEL_MARGIN = 8;
const PANEL_TAB_STOPS =
  'a[href]:not([tabindex="-1"]), button:not(:disabled):not([tabindex="-1"]), input:not(:disabled)';

/**
 * The shell's app switcher: a grid button that drops the launcher below it, on
 * every Learn, Jobs and ERP page and in the admin console. Picking an app moves
 * there in place; `onOpen` lets a host with its own navigation rules (the
 * console's unsaved-changes guard) make the move instead.
 */
export function AppLauncherMenu({
  onOpen = navigateToAppUrl,
  canLaunchPlatformAdmin = false,
}: {
  readonly onOpen?: ((href: string) => void) | undefined;
  readonly canLaunchPlatformAdmin?: boolean | undefined;
}) {
  const apps = useLauncherApps();
  const { isGuest, canOpenAdmin } = useErpViewerAccess();
  const { config: siteConfig, configTrusted: siteConfigTrusted } = useSiteConfig();
  const pathname = useAppPathname();
  const activeMode = productModeForPathname(pathname);
  const showAllApps = !isGuest && activeMode === 'erp';
  const erpEnabled = isExtendedFeatureFlagEnabled(siteConfig, 'erp', {
    configTrusted: siteConfigTrusted,
  });
  const products = [
    {
      id: 'learn',
      label: 'Tech Prep',
      href: '/learn',
      icon: CompassIcon,
      active: activeMode === 'learn',
    },
    {
      id: 'jobs',
      label: 'Linear Jobs',
      href: '/jobs',
      icon: BriefcaseIcon,
      active: activeMode === 'jobs',
    },
    ...(erpEnabled && !isGuest
      ? [
          {
            id: 'erp',
            label: 'Linear ERP',
            href: '/erp',
            icon: LayersIcon,
            active: activeMode === 'erp',
          },
        ]
      : []),
    ...(canOpenAdmin
      ? [{ id: 'admin', label: 'Admin', href: getAdminUrl(), icon: ShieldCheckIcon, active: false }]
      : []),
    ...(canLaunchPlatformAdmin
      ? [
          {
            id: 'platform-admin',
            label: 'ERP Platform',
            href: getAdminUrl('erp'),
            icon: ServerCogIcon,
            active: false,
          },
        ]
      : []),
  ];
  const [open, setOpen] = useState(false);
  const [menuVersion, setMenuVersion] = useState(0);
  const [anchor, setAnchor] = useState<CSSProperties>({});
  const triggerRef = useRef<HTMLButtonElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const searchRef = useRef<HTMLInputElement>(null);
  const panelId = useId();
  const currentId = currentLauncherAppId(apps, pathname);

  const showMenu = () => {
    setMenuVersion((version) => version + 1);
    setOpen(true);
  };

  const openApp = (href: string) => {
    setOpen(false);
    onOpen(href);
  };

  // Any navigation (a tile, the palette, back/forward) leaves the menu closed.
  useEffect(() => setOpen(false), [pathname]);

  // Whichever way the viewer got here, the app they are in becomes their most recent.
  useEffect(() => {
    if (currentId) updateErpPrefs((prefs) => withRecentApp(prefs, currentId));
  }, [currentId]);

  useLayoutEffect(() => {
    if (!open) return undefined;
    const place = () => {
      const trigger = triggerRef.current;
      if (!trigger) return;
      const rect = trigger.getBoundingClientRect();
      const rtl = getComputedStyle(trigger).direction === 'rtl';
      const width = Math.min(PANEL_WIDTH, window.innerWidth - PANEL_MARGIN * 2);
      const start = rtl ? rect.right - width : rect.left;
      const left = Math.max(
        PANEL_MARGIN,
        Math.min(start, window.innerWidth - width - PANEL_MARGIN),
      );
      const top = rect.bottom + 6;
      const maxHeight = Math.min(PANEL_MAX_HEIGHT, window.innerHeight - top - PANEL_MARGIN);
      setAnchor({ top, left, width, maxHeight });
    };
    place();
    window.addEventListener('resize', place);
    return () => window.removeEventListener('resize', place);
  }, [open]);

  useEffect(() => {
    if (!open) return undefined;
    // A touch keyboard would cover the tiles the menu was opened to show.
    if (window.matchMedia?.('(pointer: coarse)').matches) panelRef.current?.focus();
    else searchRef.current?.focus();
    const dismiss = (event: Event) => {
      const target = event.target as Node;
      if (panelRef.current?.contains(target) || triggerRef.current?.contains(target)) return;
      setOpen(false);
    };
    document.addEventListener('pointerdown', dismiss, true);
    document.addEventListener('focusin', dismiss);
    return () => {
      document.removeEventListener('pointerdown', dismiss, true);
      document.removeEventListener('focusin', dismiss);
    };
  }, [open]);

  const onPanelKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      setOpen(false);
      triggerRef.current?.focus({ preventScroll: true });
      return;
    }
    if (event.key !== 'Tab') return;
    // Tab stays in the menu: search, the tiles (one stop), then the footer link.
    const stops = Array.from(
      panelRef.current?.querySelectorAll<HTMLElement>(PANEL_TAB_STOPS) ?? [],
    );
    const first = stops[0];
    const last = stops.at(-1);
    if (!first || !last) return;
    const active = document.activeElement;
    if (event.shiftKey && (active === first || active === panelRef.current)) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && active === last) {
      event.preventDefault();
      first.focus();
    }
  };

  if (apps.length === 0) return null;

  return (
    <>
      <button
        tabIndex={0}
        ref={triggerRef}
        type="button"
        className="app-header__icon-btn erp-launcher__trigger inline-flex shrink-0 items-center justify-center rounded-lg text-ink2 transition-colors hover:bg-surface-200 hover:text-ink"
        aria-label="Apps"
        title="Apps"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-controls={menuVersion > 0 ? panelId : undefined}
        onClick={() => (open ? setOpen(false) : showMenu())}
        onKeyDown={(event) => {
          if (event.key !== 'ArrowDown' || open) return;
          event.preventDefault();
          showMenu();
        }}
      >
        <svg
          viewBox="0 0 20 20"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.45"
          className="erp-launcher__trigger-icon size-5"
          aria-hidden="true"
        >
          <rect x="2.75" y="2.75" width="5.5" height="5.5" rx="1.4" />
          <rect x="2.75" y="11.75" width="5.5" height="5.5" rx="1.4" />
          <rect x="11.75" y="11.75" width="5.5" height="5.5" rx="1.4" />
          <rect x="11.75" y="2.75" width="5.5" height="5.5" rx="1.4" fill="currentColor" />
        </svg>
      </button>
      {menuVersion > 0 &&
        createPortal(
          <div
            ref={panelRef}
            id={panelId}
            role="dialog"
            aria-label="Apps"
            hidden={!open}
            inert={!open}
            aria-hidden={!open || undefined}
            tabIndex={-1}
            style={anchor}
            className="erp-launcher-menu border-border-overlay bg-overlay"
            onKeyDown={onPanelKeyDown}
          >
            <AppLauncherGrid
              key={menuVersion}
              apps={apps}
              variant="menu"
              onOpen={openApp}
              searchRef={searchRef}
              footer={
                <div className="flex w-full flex-col gap-2">
                  <div
                    role="group"
                    aria-label="Products"
                    className="flex flex-wrap gap-1 border-b border-border-muted pb-2"
                  >
                    {products.map((product) => {
                      const Icon = product.icon;
                      return (
                        <a
                          key={product.id}
                          href={product.href}
                          aria-current={product.active ? 'true' : undefined}
                          onClick={(event) => {
                            if (!isPlainLeftClick(event)) return;
                            event.preventDefault();
                            openApp(product.href);
                          }}
                          className={cn(
                            focusRing,
                            chromeText.xs,
                            'inline-flex min-h-8 items-center gap-1.5 rounded-[var(--radius)] border px-2 font-medium no-underline transition-colors pointer-coarse:min-h-10',
                            product.active
                              ? 'border-border-control-hover bg-surface-200 text-ink'
                              : 'border-border-muted bg-surface-100 text-ink2 hover:bg-surface-200 hover:text-ink',
                          )}
                        >
                          <Icon aria-hidden="true" className="size-3.5 shrink-0" />
                          <span>{product.label}</span>
                        </a>
                      );
                    })}
                  </div>
                  {showAllApps ? (
                    <a
                      href={ERP_PATHS.apps}
                      onClick={(event) => {
                        if (!isPlainLeftClick(event)) return;
                        event.preventDefault();
                        openApp(ERP_PATHS.apps);
                      }}
                      className={cn(chromeText.sm, focusRing, 'erp-launcher-menu__all')}
                    >
                      All apps
                      <ArrowRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
                    </a>
                  ) : null}
                </div>
              }
            />
          </div>,
          document.body,
        )}
    </>
  );
}
