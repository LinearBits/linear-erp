import { useCallback, useEffect, useId, useRef, useState, type KeyboardEvent } from 'react';
import { createPortal } from 'react-dom';
import {
  BriefcaseIcon,
  Building2Icon,
  CheckIcon,
  ChevronsUpDownIcon,
  CompassIcon,
  ServerCogIcon,
  ShieldCheckIcon,
  type LucideIcon,
} from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL, SidebarTooltip } from '@linearbits/sdk/ui';
import { useAnchoredPopover } from '@linearbits/design/ui/useAnchoredPopover';
import { getAdminUrl } from '@/lib/adminUrl';

export type ActiveSidebarProduct = 'learn' | 'jobs' | 'erp';

interface ProductDestination {
  readonly id: string;
  readonly label: string;
  readonly subtitle: string;
  readonly href: string;
  readonly icon: LucideIcon;
  readonly hue: string;
  readonly active: boolean;
  readonly group: 'products' | 'admin';
}

/**
 * Compact top-of-rail product switcher for Tech Prep, Linear Jobs, Linear ERP,
 * and Admin Console. Keeps the sidebar body focused on the active product
 * without duplicating another product's entire link tree underneath.
 */
export function ProductSwitcher({
  activeProduct,
  collapsed,
  showTooltips = collapsed,
  isGuest,
  hasLearn,
  hasCareer,
  erpEnabled,
  canOpenAdmin,
  canLaunchPlatformAdmin,
  onSelect,
  onOpenChange,
}: {
  readonly activeProduct: ActiveSidebarProduct;
  readonly collapsed: boolean;
  readonly showTooltips?: boolean | undefined;
  readonly isGuest: boolean;
  readonly hasLearn: boolean;
  readonly hasCareer: boolean;
  readonly erpEnabled: boolean;
  readonly canOpenAdmin: boolean;
  readonly canLaunchPlatformAdmin: boolean;
  readonly onSelect: (href: string) => void;
  readonly onOpenChange?: ((open: boolean) => void) | undefined;
}) {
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

  const destinations: ProductDestination[] = [];
  if (hasLearn) {
    destinations.push({
      id: 'learn',
      label: 'Tech Prep',
      subtitle: 'DSA · System Design · Memory',
      href: '/learn',
      icon: CompassIcon,
      hue: 'teal',
      active: activeProduct === 'learn',
      group: 'products',
    });
  }
  if (hasCareer) {
    destinations.push({
      id: 'jobs',
      label: 'Linear Jobs',
      subtitle: 'Search · Résumés · Pipeline',
      href: '/jobs',
      icon: BriefcaseIcon,
      hue: 'teal',
      active: activeProduct === 'jobs',
      group: 'products',
    });
  }
  if (!isGuest && erpEnabled) {
    destinations.push({
      id: 'erp',
      label: 'Linear ERP',
      subtitle: 'Business suites & workspaces',
      href: '/erp',
      icon: Building2Icon,
      hue: 'indigo',
      active: activeProduct === 'erp',
      group: 'products',
    });
  }
  if (canOpenAdmin) {
    destinations.push({
      id: 'admin',
      label: 'Admin console',
      subtitle: 'Operations & content',
      href: getAdminUrl(),
      icon: ShieldCheckIcon,
      hue: 'indigo',
      active: false,
      group: 'admin',
    });
  }
  if (canLaunchPlatformAdmin) {
    destinations.push({
      id: 'platform-admin',
      label: canOpenAdmin ? 'ERP platform' : 'Platform Admin',
      subtitle: 'Tenant & suite governance',
      href: getAdminUrl('erp'),
      icon: ServerCogIcon,
      hue: 'indigo',
      active: false,
      group: 'admin',
    });
  }

  const current =
    destinations.find((d) => d.active) ??
    (activeProduct === 'erp'
      ? {
          id: 'erp',
          label: 'Linear ERP',
          subtitle: 'Business suites & workspaces',
          href: '/erp',
          icon: Building2Icon,
          hue: 'indigo',
          active: true,
          group: 'products' as const,
        }
      : (destinations[0] ?? {
          id: 'learn',
          label: activeProduct === 'jobs' ? 'Linear Jobs' : 'Tech Prep',
          subtitle: activeProduct === 'jobs' ? 'Search · Pipeline' : 'Full Stack · DSA',
          href: activeProduct === 'jobs' ? '/jobs' : '/learn',
          icon: activeProduct === 'jobs' ? BriefcaseIcon : CompassIcon,
          hue: 'teal',
          active: true,
          group: 'products' as const,
        }));

  const productItems = destinations.filter((d) => d.group === 'products');
  const adminItems = destinations.filter((d) => d.group === 'admin');
  const canSwitch = destinations.length > 1;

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
    placement: 'below',
    align: 'left',
    panelWidth: 224,
    gap: 6,
  });

  useEffect(() => {
    if (!open || !openedByKeyboardRef.current) return;
    openedByKeyboardRef.current = false;
    const panel = panelRef.current;
    const activeItem =
      panel?.querySelector<HTMLAnchorElement>('[role="menuitem"][aria-current="page"]') ??
      panel?.querySelector<HTMLAnchorElement>('[role="menuitem"]');
    activeItem?.focus({ preventScroll: true });
  }, [open, panelRef]);

  const onMenuKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const items = Array.from(
      event.currentTarget.querySelectorAll<HTMLElement>('[role="menuitem"]'),
    );
    if (!items.length) return;
    const index = items.indexOf(document.activeElement as HTMLElement);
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

  const CurrentIcon = current.icon;

  const renderDestination = (item: ProductDestination) => {
    const Icon = item.icon;
    return (
      <a
        key={item.id}
        href={item.href}
        role="menuitem"
        aria-current={item.active ? 'page' : undefined}
        onClick={(event) => {
          if (
            !event.metaKey &&
            !event.ctrlKey &&
            !event.shiftKey &&
            !event.altKey &&
            event.button === 0
          ) {
            event.preventDefault();
            close(false);
            onSelect(item.href);
          }
        }}
        className={cn(
          focusRing,
          RADIUS_CTRL,
          'flex items-center gap-2 px-2 py-1.5 text-left transition-colors',
          item.active
            ? 'bg-surface-200 font-medium text-ink'
            : 'text-ink2 hover:bg-surface-200 hover:text-ink',
        )}
      >
        <span
          aria-hidden="true"
          data-erp-hue={item.hue}
          className="erp-chip grid size-6 shrink-0 place-items-center"
        >
          <Icon className="size-3.5" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block truncate text-[0.8125rem] leading-tight">{item.label}</span>
          <span className={cn(chromeText.xs, 'block truncate text-ink3')}>{item.subtitle}</span>
        </span>
        {item.active && <CheckIcon aria-hidden="true" className="size-3.5 shrink-0 text-accent" />}
      </a>
    );
  };

  const menu = open ? (
    <div
      ref={panelRef}
      id={menuId}
      role="menu"
      aria-labelledby={labelId}
      onKeyDown={onMenuKeyDown}
      style={{ ...panelStyle, zIndex: 'var(--z-menu, 95)' }}
      className="fixed min-w-[14rem] rounded-lg border border-border-overlay bg-overlay p-1 text-ink shadow-theme-lg"
    >
      <div id={labelId} className="heading-meta px-2 py-1 text-foreground-lighter">
        Switch product
      </div>
      <div className="flex flex-col gap-0.5">{productItems.map(renderDestination)}</div>
      {adminItems.length > 0 && (
        <>
          <hr aria-hidden="true" className="my-1 border-0 border-t border-border-muted" />
          <div className="flex flex-col gap-0.5">{adminItems.map(renderDestination)}</div>
        </>
      )}
    </div>
  ) : null;

  return (
    <div className="erp-rail__identity flex shrink-0 flex-col border-b border-border-default">
      <SidebarTooltip
        label={canSwitch ? `${current.label} — Switch product` : current.label}
        enabled={showTooltips && !open}
      >
        <button
          tabIndex={0}
          ref={triggerRef}
          type="button"
          aria-label={canSwitch ? `Switch product (current: ${current.label})` : current.label}
          aria-haspopup={canSwitch ? 'menu' : undefined}
          aria-expanded={canSwitch ? open : undefined}
          aria-controls={canSwitch && open ? menuId : undefined}
          onClick={() => {
            if (!canSwitch) {
              onSelect(current.href);
              return;
            }
            setOpenState(!openRef.current);
          }}
          onKeyDown={(event) => {
            if (
              canSwitch &&
              (event.key === 'ArrowDown' || event.key === 'Enter' || event.key === ' ')
            ) {
              openedByKeyboardRef.current = true;
            }
          }}
          className={cn(
            focusRing,
            RADIUS_CTRL,
            'erp-rail__workspace flex w-full min-w-0 items-center gap-2 text-left transition-colors hover:bg-surface-200',
            collapsed ? 'justify-center px-0' : 'px-1.5',
            open && 'bg-surface-200',
          )}
        >
          <span
            aria-hidden="true"
            data-erp-hue={current.hue}
            className={cn(chromeText.tight, 'erp-chip size-7 shrink-0 font-bold')}
          >
            <CurrentIcon className="size-3.5" />
          </span>
          {!collapsed && (
            <>
              <span className="min-w-0 flex-1">
                <span className={cn(chromeText.sm, 'block truncate font-semibold text-ink')}>
                  {current.label}
                </span>
              </span>
              {canSwitch && (
                <ChevronsUpDownIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
              )}
            </>
          )}
        </button>
      </SidebarTooltip>
      {menu && typeof document !== 'undefined' ? createPortal(menu, document.body) : menu}
    </div>
  );
}
