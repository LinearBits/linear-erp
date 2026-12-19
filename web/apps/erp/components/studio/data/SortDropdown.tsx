import { useEffect, useId, useRef, useState } from 'react';
import { ArrowDownNarrowWideIcon, ArrowDownWideNarrowIcon, CheckIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface SortDropdownOption {
  readonly label: string;
  readonly value: string;
}

export interface SortDropdownProps {
  readonly options: readonly SortDropdownOption[];
  /** Encoded as `<column>_asc` or `<column>_desc`. */
  readonly value: string;
  readonly onChange: (value: string) => void;
  readonly labelPrefix?: string | undefined;
  readonly disabled?: boolean | undefined;
  readonly className?: string | undefined;
}

/**
 * SortDropdown — compact column + ascending/descending sort picker with radio
 * semantics and Escape/outside dismissal.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/SortDropdown.tsx`
 * (Apache-2.0).
 */
export function SortDropdown({
  options,
  value,
  onChange,
  labelPrefix = 'Sorted by',
  disabled = false,
  className,
}: SortDropdownProps) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const menuId = useId();

  const lastUnderscore = value.lastIndexOf('_');
  const sortColumn = lastUnderscore > 0 ? value.slice(0, lastUnderscore) : value;
  const sortOrder = lastUnderscore > 0 ? value.slice(lastUnderscore + 1) : 'asc';
  const columnLabel = options.find((opt) => opt.value === sortColumn)?.label ?? sortColumn;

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

  const choose = (next: string) => {
    onChange(next);
    setOpen(false);
    triggerRef.current?.focus();
  };

  return (
    <div ref={rootRef} className={cn('relative inline-block', className)}>
      <button tabIndex={0}
        ref={triggerRef}
        type="button"
        disabled={disabled}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        onClick={() => setOpen((prev) => !prev)}
        className={cn(
          focusRing,
          chromeText.xs,
          'inline-flex h-8 items-center gap-1.5 rounded-[var(--radius)] border border-border-default bg-surface-100 px-2.5 font-medium text-ink transition-colors hover:border-border-control-hover disabled:cursor-not-allowed disabled:opacity-50',
        )}
      >
        {sortOrder === 'desc' ? (
          <ArrowDownWideNarrowIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
        ) : (
          <ArrowDownNarrowWideIcon aria-hidden="true" className="size-3.5 shrink-0 text-ink3" />
        )}
        <span>
          {labelPrefix} {columnLabel}
        </span>
      </button>

      {open && (
        <div
          id={menuId}
          role="menu"
          aria-label="Sort options"
          className="absolute start-0 z-50 mt-1.5 w-56 overflow-hidden rounded-[var(--radius)] border border-border-overlay bg-overlay py-1 shadow-theme-lg"
        >
          {options.map((option) => (
            <div key={option.value} className="border-b border-border-default/60 py-1 last:border-b-0">
              <div className={cn(chromeText.tight, 'px-2.5 pb-1 font-medium text-ink3')}>
                {option.label}
              </div>
              {(['asc', 'desc'] as const).map((dir) => {
                const optionValue = `${option.value}_${dir}`;
                const active = value === optionValue;
                return (
                  <button tabIndex={0}
                    key={optionValue}
                    type="button"
                    role="menuitemradio"
                    aria-checked={active}
                    onClick={() => choose(optionValue)}
                    className={cn(
                      focusRing,
                      chromeText.xs,
                      'flex w-full items-center justify-between px-2.5 py-1 text-start text-ink2 transition-colors hover:bg-surface-100 hover:text-ink',
                      active && 'bg-surface-100 font-medium text-ink',
                    )}
                  >
                    <span>{dir === 'asc' ? 'Ascending' : 'Descending'}</span>
                    {active && <CheckIcon aria-hidden="true" className="size-3.5 text-accent" />}
                  </button>
                );
              })}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
