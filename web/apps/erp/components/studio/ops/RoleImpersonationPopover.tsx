import { useEffect, useId, useRef, useState } from 'react';
import { CheckIcon, ChevronDownIcon, ShieldIcon, UserIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface RoleImpersonationOption {
  readonly id: string;
  readonly label: string;
  readonly description?: string | undefined;
  readonly assuranceLevel?: string | undefined;
}

export interface RoleImpersonationPopoverProps {
  readonly roles: readonly RoleImpersonationOption[];
  readonly activeRoleId: string;
  readonly onSelectRole: (roleId: string) => void;
  readonly header?: string | undefined;
  readonly align?: 'start' | 'end' | undefined;
  readonly userPreviewLabel?: string | undefined;
  readonly className?: string | undefined;
}

/**
 * RoleImpersonationPopover — toolbar popover allowing workspace owners/QA to
 * preview permissions and UI surfaces as another role without switching
 * sessions.
 *
 * Adapted from Supabase Studio
 * `apps/studio/components/interfaces/RoleImpersonationSelector/RoleImpersonationPopover.tsx`
 * (Apache-2.0).
 */
export function RoleImpersonationPopover({
  roles,
  activeRoleId,
  onSelectRole,
  header = 'Preview as role',
  align = 'end',
  userPreviewLabel,
  className,
}: RoleImpersonationPopoverProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuId = useId();
  const current = roles.find((r) => r.id === activeRoleId);

  useEffect(() => {
    if (!open) return undefined;
    const onPointerDown = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) setOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false);
        triggerRef.current?.focus();
      }
    };
    document.addEventListener('mousedown', onPointerDown);
    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('mousedown', onPointerDown);
      document.removeEventListener('keydown', onKeyDown);
    };
  }, [open]);

  return (
    <div ref={rootRef} className={cn('relative inline-block', className)}>
      <button
        tabIndex={0}
        ref={triggerRef}
        type="button"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((prev) => !prev)}
        className={cn(
          focusRing,
          chromeText.xs,
          'inline-flex h-7 items-center gap-1.5 rounded-[var(--radius)] border border-border-control bg-surface-100 px-2.5 text-ink transition-colors hover:border-border-control-hover',
        )}
      >
        <ShieldIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
        <span className="text-ink3">Role</span>
        <span className="font-medium">{current?.label ?? activeRoleId}</span>
        {userPreviewLabel && (
          <span className="inline-flex max-w-28 items-center gap-1 rounded-full bg-surface-200 px-1.5 py-0.5 text-ink2">
            <UserIcon aria-hidden="true" className="size-3 shrink-0" />
            <span className="truncate">{userPreviewLabel}</span>
          </span>
        )}
        {current?.assuranceLevel && (
          <span className={cn(chromeText.tight, 'text-ink3')}>{current.assuranceLevel}</span>
        )}
        <ChevronDownIcon
          aria-hidden="true"
          className={cn('size-3 shrink-0 text-ink3 transition-transform', open && 'rotate-180')}
        />
      </button>

      {open && (
        <div
          id={menuId}
          role="menu"
          aria-label={header}
          className={cn(
            'absolute z-50 mt-1.5 w-64 overflow-hidden rounded-[var(--radius)] border border-border-overlay bg-overlay shadow-theme-lg',
            align === 'end' ? 'end-0' : 'start-0',
          )}
        >
          <div className="border-b border-border-default bg-surface-200 px-3 py-1.5">
            <p className={cn(chromeText.xs, 'font-medium text-ink2')}>{header}</p>
          </div>
          <div className="py-1">
            {roles.map((role) => {
              const active = role.id === activeRoleId;
              return (
                <button
                  tabIndex={0}
                  key={role.id}
                  type="button"
                  role="menuitemradio"
                  aria-checked={active}
                  onClick={() => {
                    onSelectRole(role.id);
                    setOpen(false);
                    triggerRef.current?.focus();
                  }}
                  className={cn(
                    focusRing,
                    'flex w-full items-start justify-between gap-2 px-3 py-2 text-start transition-colors hover:bg-surface-100',
                    active && 'bg-surface-100',
                  )}
                >
                  <div className="min-w-0 space-y-0.5">
                    <div className={cn(chromeText.xs, 'font-medium text-ink')}>{role.label}</div>
                    {role.description && (
                      <p className={cn(chromeText.tight, 'text-ink3')}>{role.description}</p>
                    )}
                  </div>
                  {active && (
                    <CheckIcon
                      aria-hidden="true"
                      className="mt-0.5 size-3.5 shrink-0 text-accent"
                    />
                  )}
                </button>
              );
            })}
          </div>
        </div>
      )}
    </div>
  );
}
