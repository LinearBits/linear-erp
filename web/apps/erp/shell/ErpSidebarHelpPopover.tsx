import { useCallback, useEffect, useId, useRef, useState, type KeyboardEvent } from 'react';
import { createPortal } from 'react-dom';
import { Building2Icon, CircleHelpIcon, CompassIcon, InfoIcon, KeyboardIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, SidebarTooltip } from '@linearbits/sdk/ui';
import { useAnchoredPopover } from '@linearbits/design/ui/useAnchoredPopover';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { productModeForPathname } from '@/lib/navigation/productMode';
import { useAppPathname } from '@/lib/navigation/useAppLocation';
import { useNavRegistry } from '@/shell/navRegistryContext';
import { openErpShortcuts } from '@erp/hooks/erpEvents';

interface HelpAction {
  readonly id: string;
  readonly label: string;
  readonly icon: typeof InfoIcon;
  readonly onSelect: () => void;
}

/**
 * Compact Help & Support popover button docked in the sidebar footer beside
 * the Supabase Sidebar Control button — replaces the 5 inline Help rows that
 * used to consume scrolling space inside the sidebar body.
 */
export function ErpSidebarHelpPopover({
  collapsed,
  showTooltips = collapsed,
  onNavigate,
  onOpenChange,
}: {
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly onNavigate?: (() => void) | undefined;
  readonly onOpenChange?: ((open: boolean) => void) | undefined;
}) {
  const { groups } = useNavRegistry();
  const pathname = useAppPathname();
  const isErpMode = productModeForPathname(pathname) === 'erp';
  const [open, setOpen] = useState(false);
  const openRef = useRef(false);
  const onOpenChangeRef = useRef(onOpenChange);
  onOpenChangeRef.current = onOpenChange;
  const openedByKeyboardRef = useRef(false);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuId = useId();
  const labelId = useId();

  const setOpenState = useCallback((next: boolean) => {
    if (openRef.current === next) return;
    openRef.current = next;
    setOpen(next);
    onOpenChangeRef.current?.(next);
  }, []);

  useEffect(
    () => () => {
      if (openRef.current) {
        openRef.current = false;
        onOpenChangeRef.current?.(false);
      }
    },
    [],
  );

  const supportGroup = groups.find((group) => group.id === 'support');
  const baseActions: readonly HelpAction[] =
    supportGroup && supportGroup.items.length > 0
      ? supportGroup.items
          .filter((item) => item.id !== 'theme')
          .map((item) => ({
            id: item.id,
            label: item.label,
            icon: item.icon,
            onSelect: () => {
              item.onSelect();
              onNavigate?.();
            },
          }))
      : [
          {
            id: 'help',
            label: 'Help center',
            icon: CompassIcon,
            onSelect: () => {
              navigateToAppUrl('/help');
              onNavigate?.();
            },
          },
          {
            id: 'about',
            label: 'About',
            icon: InfoIcon,
            onSelect: () => {
              navigateToAppUrl('/about');
              onNavigate?.();
            },
          },
          {
            id: 'company',
            label: 'Company',
            icon: Building2Icon,
            onSelect: () => {
              navigateToAppUrl('/company');
              onNavigate?.();
            },
          },
        ];
  const actions: readonly HelpAction[] =
    isErpMode && !baseActions.some((item) => item.id === 'shortcuts')
      ? [
          {
            id: 'shortcuts',
            label: 'Keyboard shortcuts',
            icon: KeyboardIcon,
            onSelect: () => {
              openErpShortcuts();
              onNavigate?.();
            },
          },
          ...baseActions,
        ]
      : baseActions;

  const close = useCallback(
    (restoreFocus = false) => {
      setOpenState(false);
      if (restoreFocus) {
        requestAnimationFrame(() => triggerRef.current?.focus({ preventScroll: true }));
      }
    },
    [setOpenState],
  );

  const handleCloseFromPopover = useCallback(() => {
    setOpenState(false);
  }, [setOpenState]);

  const { panelRef, panelStyle } = useAnchoredPopover({
    open,
    onClose: handleCloseFromPopover,
    anchorRef: triggerRef,
    placement: 'above',
    align: 'left',
    panelWidth: 212,
    gap: 6,
  });

  useEffect(() => {
    if (!open || !openedByKeyboardRef.current) return;
    openedByKeyboardRef.current = false;
    panelRef.current?.querySelector<HTMLButtonElement>('[role="menuitem"]')?.focus({
      preventScroll: true,
    });
  }, [open, panelRef]);

  const onMenuKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const items = Array.from(
      event.currentTarget.querySelectorAll<HTMLButtonElement>('[role="menuitem"]'),
    );
    if (!items.length) return;
    const index = items.indexOf(document.activeElement as HTMLButtonElement);
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      items[(index + 1 + items.length) % items.length]?.focus({ preventScroll: true });
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      items[(index - 1 + items.length) % items.length]?.focus({ preventScroll: true });
    } else if (event.key === 'Home') {
      event.preventDefault();
      items[0]?.focus({ preventScroll: true });
    } else if (event.key === 'End') {
      event.preventDefault();
      items[items.length - 1]?.focus({ preventScroll: true });
    } else if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      close(true);
    } else if (event.key === 'Tab') {
      close(false);
    }
  };

  const menu = open ? (
    <div
      ref={panelRef}
      id={menuId}
      role="menu"
      aria-labelledby={labelId}
      onKeyDown={onMenuKeyDown}
      style={{ ...panelStyle, zIndex: 'var(--z-menu, 95)' }}
      className="fixed min-w-[13.25rem] rounded-lg border border-border-overlay bg-overlay p-1 text-ink shadow-theme-lg"
    >
      <div id={labelId} className="heading-meta px-2 py-1.5 text-foreground-lighter">
        Help &amp; support
      </div>
      <hr aria-hidden="true" className="my-1 border-0 border-t border-border-muted" />
      <div className="flex flex-col gap-0.5">
        {actions.map((action) => {
          const Icon = action.icon;
          return (
            <button
              tabIndex={0}
              key={action.id}
              type="button"
              role="menuitem"
              onClick={() => {
                close(false);
                action.onSelect();
              }}
              className={cn(
                focusRing,
                RADIUS_CTRL,
                'flex w-full items-center gap-2 px-2 py-1.5 text-start text-[0.8125rem] text-ink2 transition-colors hover:bg-surface-200 hover:text-ink',
              )}
            >
              <Icon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
              <span className="truncate">{action.label}</span>
            </button>
          );
        })}
      </div>
    </div>
  ) : null;

  return (
    <>
      <SidebarTooltip label="Help & support" enabled={showTooltips && !open}>
        <button
          tabIndex={0}
          ref={triggerRef}
          type="button"
          aria-label="Help & support"
          aria-haspopup="menu"
          aria-expanded={open}
          aria-controls={open ? menuId : undefined}
          title={collapsed ? undefined : 'Help & support'}
          onClick={() => setOpenState(!openRef.current)}
          onKeyDown={(event) => {
            if (
              event.key === 'ArrowUp' ||
              event.key === 'ArrowDown' ||
              event.key === 'Enter' ||
              event.key === ' '
            ) {
              openedByKeyboardRef.current = true;
            }
          }}
          className={cn(
            focusRing,
            RADIUS_CTRL,
            'inline-flex h-8 shrink-0 items-center justify-center gap-1.5 text-ink3 transition-colors hover:bg-surface-200 hover:text-ink',
            collapsed ? 'w-8 px-0' : 'px-2',
            open && 'bg-surface-200 text-ink',
          )}
        >
          <CircleHelpIcon aria-hidden="true" className="size-4 shrink-0" strokeWidth={1.65} />
          {!collapsed && <span className={cn(chromeText.xs, 'font-medium')}>Help</span>}
        </button>
      </SidebarTooltip>
      {menu && typeof document !== 'undefined' ? createPortal(menu, document.body) : menu}
    </>
  );
}
