import {
  forwardRef,
  useEffect,
  useId,
  useRef,
  useState,
  type HTMLAttributes,
  type KeyboardEvent,
  type MouseEventHandler,
  type ReactNode,
} from 'react';
import { ChevronRightIcon, MoreVerticalIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface ResourceListProps extends HTMLAttributes<HTMLDivElement> {
  readonly children?: ReactNode | undefined;
}

/**
 * ResourceList — hairline-bordered card container for stacked `ResourceItem` rows.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/Resource/ResourceList.tsx`
 * (Apache-2.0).
 */
export const ResourceList = forwardRef<HTMLDivElement, ResourceListProps>(
  ({ children, className, ...props }, ref) => (
    <div
      ref={ref}
      className={cn(
        'divide-y divide-border-default overflow-hidden rounded-[var(--radius)] border border-border-default bg-surface-100',
        className,
      )}
      {...props}
    >
      {children}
    </div>
  ),
);

ResourceList.displayName = 'ResourceList';

export interface ResourceAction {
  readonly label: string;
  readonly onClick: () => void;
  readonly destructive?: boolean | undefined;
}

export interface ResourceItemProps extends Omit<HTMLAttributes<HTMLDivElement>, 'onAuxClick'> {
  readonly media?: ReactNode | undefined;
  readonly meta?: ReactNode | undefined;
  readonly actions?: readonly ResourceAction[] | undefined;
  readonly href?: string | undefined;
  readonly target?: string | undefined;
  readonly rel?: string | undefined;
  readonly onClick?: (() => void) | undefined;
  readonly onAuxClick?: MouseEventHandler<HTMLElement> | undefined;
  readonly children?: ReactNode | undefined;
}

/**
 * ResourceItem — hairline resource row with leading media slot, trailing meta,
 * overflow action menu, and link/button keyboard handling.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/Resource/ResourceItem.tsx`
 * (Apache-2.0).
 */
export const ResourceItem = forwardRef<HTMLDivElement, ResourceItemProps>(
  (
    {
      media,
      meta,
      actions,
      href,
      target,
      rel,
      onClick,
      onAuxClick,
      children,
      className,
      onKeyDown,
      role,
      tabIndex,
      ...props
    },
    ref,
  ) => {
    const [menuOpen, setMenuOpen] = useState(false);
    const menuRef = useRef<HTMLDivElement>(null);
    const menuId = useId();

    useEffect(() => {
      if (!menuOpen) return undefined;
      const onPointerDown = (event: MouseEvent) => {
        if (menuRef.current && !menuRef.current.contains(event.target as Node)) setMenuOpen(false);
      };
      const onDocKey = (event: globalThis.KeyboardEvent) => {
        if (event.key === 'Escape') setMenuOpen(false);
      };
      document.addEventListener('mousedown', onPointerDown);
      document.addEventListener('keydown', onDocKey);
      return () => {
        document.removeEventListener('mousedown', onPointerDown);
        document.removeEventListener('keydown', onDocKey);
      };
    }, [menuOpen]);

    const handleKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
      onKeyDown?.(event);
      if (event.defaultPrevented || !onClick || event.target !== event.currentTarget) return;
      if (event.key === 'Enter' || event.key === ' ') {
        event.preventDefault();
        onClick();
      }
    };

    const body = (
      <>
        {media && (
          <div className="flex shrink-0 items-center justify-center text-ink3">{media}</div>
        )}
        <div className="min-w-0 flex-1">{children}</div>
        {meta && <div className="shrink-0">{meta}</div>}
        {actions && actions.length > 0 ? (
          <div ref={menuRef} className="relative shrink-0">
            <button tabIndex={0}
              type="button"
              aria-label="More actions"
              aria-haspopup="menu"
              aria-expanded={menuOpen}
              aria-controls={menuOpen ? menuId : undefined}
              onClick={(event) => {
                event.stopPropagation();
                event.preventDefault();
                setMenuOpen((prev) => !prev);
              }}
              className={cn(
                focusRing,
                'inline-flex size-7 items-center justify-center rounded-[calc(var(--radius)-2px)] text-ink3 transition-colors hover:bg-surface-200 hover:text-ink',
              )}
            >
              <MoreVerticalIcon aria-hidden="true" className="size-4" />
            </button>
            {menuOpen && (
              <div
                id={menuId}
                role="menu"
                className="absolute end-0 z-50 mt-1 min-w-36 overflow-hidden rounded-[var(--radius)] border border-border-overlay bg-overlay py-1 shadow-theme-lg"
              >
                {actions.map((action) => (
                  <button tabIndex={0}
                    key={action.label}
                    type="button"
                    role="menuitem"
                    onClick={(event) => {
                      event.stopPropagation();
                      event.preventDefault();
                      setMenuOpen(false);
                      action.onClick();
                    }}
                    className={cn(
                      focusRing,
                      chromeText.xs,
                      'flex w-full items-center px-3 py-1.5 text-start transition-colors hover:bg-surface-100',
                      action.destructive ? 'text-bad' : 'text-ink',
                    )}
                  >
                    {action.label}
                  </button>
                ))}
              </div>
            )}
          </div>
        ) : (
          (onClick || href) && <ChevronRightIcon aria-hidden="true" className="size-4 shrink-0 text-ink3" />
        )}
      </>
    );

    const rowCls = cn(
      chromeText.sm,
      'flex items-center justify-between gap-4 px-4 py-3',
      (onClick || href) && 'cursor-pointer transition-colors hover:bg-surface-200/70',
      className,
    );

    if (href) {
      return (
        <a
          href={href}
          target={target}
          rel={rel}
          onClick={onClick}
          onAuxClick={onAuxClick}
          className={cn(focusRing, rowCls)}
        >
          {body}
        </a>
      );
    }

    return (
      <div
        ref={ref}
        role={onClick ? 'button' : role}
        tabIndex={onClick ? (tabIndex ?? 0) : tabIndex}
        onClick={onClick}
        onAuxClick={onAuxClick}
        onKeyDown={handleKeyDown}
        className={cn(onClick && focusRing, rowCls)}
        {...props}
      >
        {body}
      </div>
    );
  },
);

ResourceItem.displayName = 'ResourceItem';
