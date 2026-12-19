import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react';
import { ChevronDownIcon, SearchIcon, XIcon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing } from '@linearbits/sdk/ui';

export interface FilterPopoverGroup {
  readonly name: string;
  readonly options: readonly string[];
}

export interface FilterPopoverProps<T extends object, K extends keyof T = keyof T> {
  readonly name: string;
  readonly title?: string | undefined;
  readonly options: readonly T[];
  readonly activeOptions: readonly T[K][];
  readonly valueKey: K;
  readonly labelKey: keyof T;
  readonly onSaveFilters: (options: T[K][]) => void;
  readonly variant?: 'rectangular' | 'rounded' | undefined;
  readonly disabled?: boolean | undefined;
  readonly isMinimized?: boolean | undefined;
  readonly showOnlyButton?: boolean | undefined;
  readonly searchable?: boolean | undefined;
  readonly searchPlaceholder?: string | undefined;
  readonly clearButtonText?: string | undefined;
  readonly saveButtonText?: string | undefined;
  readonly groups?: readonly FilterPopoverGroup[] | undefined;
  readonly renderLabel?: ((option: T, value: string) => ReactNode) | undefined;
  readonly maxHeightClass?: string | undefined;
  readonly className?: string | undefined;
}

/**
 * FilterPopover — multi-select checkbox filter popover with optional search,
 * group headers, hover-revealed "Only" quick-isolate action, Clear, and Save.
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/FilterPopover.tsx`
 * (Apache-2.0).
 */
export function FilterPopover<T extends object, K extends keyof T = keyof T>({
  name,
  title,
  options,
  activeOptions,
  valueKey,
  labelKey,
  onSaveFilters,
  variant = 'rectangular',
  disabled = false,
  isMinimized = false,
  showOnlyButton = true,
  searchable = false,
  searchPlaceholder = 'Search options…',
  clearButtonText = 'Clear',
  saveButtonText = 'Save',
  groups,
  renderLabel,
  maxHeightClass = 'max-h-52',
  className,
}: FilterPopoverProps<T, K>) {
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState<readonly T[K][]>(activeOptions);
  const [search, setSearch] = useState('');
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const panelId = useId();

  useEffect(() => {
    if (!open) {
      setDraft(activeOptions);
      setSearch('');
    }
  }, [open, activeOptions]);

  useEffect(() => {
    if (!open) return undefined;
    const onPointerDown = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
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

  const optionByValue = useMemo(() => {
    const map = new Map<string, T>();
    for (const opt of options) {
      map.set(String(opt[valueKey]), opt);
    }
    return map;
  }, [options, valueKey]);

  const filteredOptions = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return options;
    return options.filter((opt) => {
      const labelText = String(opt[labelKey] ?? '').toLowerCase();
      const valText = String(opt[valueKey] ?? '').toLowerCase();
      return labelText.includes(q) || valText.includes(q);
    });
  }, [options, search, labelKey, valueKey]);

  const activeLabels = useMemo(
    () =>
      activeOptions
        .map((val) => {
          const item = optionByValue.get(String(val));
          return item ? String(item[labelKey] ?? val) : String(val);
        })
        .filter(Boolean),
    [activeOptions, optionByValue, labelKey],
  );

  const toggleValue = (val: T[K]) => {
    setDraft((prev) =>
      prev.includes(val) ? prev.filter((item) => item !== val) : [...prev, val],
    );
  };

  const handleSave = () => {
    const order = new Map<string, number>();
    options.forEach((opt, i) => order.set(String(opt[valueKey]), i));
    const sorted = [...draft].sort(
      (a, b) => (order.get(String(a)) ?? 0) - (order.get(String(b)) ?? 0),
    );
    onSaveFilters(sorted);
    setOpen(false);
    triggerRef.current?.focus();
  };

  const handleClear = () => {
    setDraft([]);
    onSaveFilters([]);
    setOpen(false);
    triggerRef.current?.focus();
  };

  const renderRow = (opt: T) => {
    const rawVal = opt[valueKey];
    const key = String(rawVal);
    const labelText = String(opt[labelKey] ?? key);
    const checked = draft.includes(rawVal);
    const inputId = `${panelId}-${key}`;
    return (
      <div key={key} className="group flex items-center gap-2">
        <input
          id={inputId}
          type="checkbox"
          checked={checked}
          onChange={() => toggleValue(rawVal)}
          className={cn(focusRing, 'size-3.5 shrink-0 cursor-pointer accent-[var(--accent)]')}
        />
        <label
          htmlFor={inputId}
          className={cn(chromeText.xs, 'min-w-0 flex-1 cursor-pointer truncate text-ink')}
        >
          {renderLabel ? renderLabel(opt, key) : labelText}
        </label>
        {showOnlyButton && (
          <button tabIndex={0}
            type="button"
            onClick={() => setDraft([rawVal])}
            className={cn(
              focusRing,
              chromeText.tight,
              'shrink-0 rounded px-1 py-0.5 text-ink3 opacity-0 transition-opacity group-hover:opacity-100 hover:text-ink focus-visible:opacity-100',
            )}
          >
            Only
          </button>
        )}
      </div>
    );
  };

  return (
    <div ref={rootRef} className={cn('relative inline-block', className)}>
      <button tabIndex={0}
        ref={triggerRef}
        type="button"
        disabled={disabled}
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={() => setOpen((prev) => !prev)}
        className={cn(
          focusRing,
          chromeText.xs,
          'inline-flex h-8 items-center gap-1.5 border px-2.5 font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50',
          variant === 'rounded' ? 'rounded-full' : 'rounded-[var(--radius)]',
          activeOptions.length > 0
            ? 'border-border-control bg-surface-100 text-ink hover:border-border-control-hover'
            : 'border-dashed border-border-default bg-transparent text-ink2 hover:bg-surface-75 hover:text-ink',
        )}
      >
        <span>{name}</span>
        {activeOptions.length > 0 && (
          <span className="text-ink2">
            :{' '}
            {isMinimized
              ? activeOptions.length
              : activeLabels.length >= 3
                ? `${activeLabels[0]} and ${activeLabels.length - 1} others`
                : activeLabels.join(', ')}
          </span>
        )}
        <ChevronDownIcon
          aria-hidden="true"
          className={cn('size-3.5 shrink-0 text-ink3 transition-transform', open && 'rotate-180')}
        />
      </button>

      {open && (
        <div
          id={panelId}
          role="dialog"
          aria-label={title ?? `Filter by ${name}`}
          className={cn(
            'absolute start-0 z-50 mt-1.5 overflow-hidden rounded-[var(--radius)] border border-border-overlay bg-overlay shadow-theme-lg',
            searchable ? 'w-64' : 'w-52',
          )}
        >
          <div className="border-b border-border-default bg-surface-200 px-3 py-1.5">
            <span className={cn(chromeText.xs, 'font-medium text-ink2')}>
              {title ?? `Select ${name.toLowerCase()}`}
            </span>
          </div>

          {searchable && (
            <div className="relative border-b border-border-default bg-surface-100 px-2.5 py-1.5">
              <SearchIcon
                aria-hidden="true"
                className="pointer-events-none absolute start-3 top-1/2 size-3.5 -translate-y-1/2 text-ink3"
              />
              <input
                type="text"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder={searchPlaceholder}
                aria-label={searchPlaceholder}
                className={cn(
                  chromeText.xs,
                  'w-full bg-transparent ps-6 pe-6 text-ink placeholder:text-ink3 focus:outline-none',
                )}
              />
              {search.length > 0 && (
                <button tabIndex={0}
                  type="button"
                  aria-label="Clear search"
                  onClick={() => setSearch('')}
                  className={cn(
                    focusRing,
                    'absolute end-2 top-1/2 -translate-y-1/2 rounded p-0.5 text-ink3 hover:text-ink',
                  )}
                >
                  <XIcon aria-hidden="true" className="size-3.5" />
                </button>
              )}
            </div>
          )}

          <div className={cn('overflow-y-auto px-3 py-2.5', maxHeightClass)}>
            {filteredOptions.length === 0 ? (
              <p className={cn(chromeText.xs, 'py-1 text-ink3')}>No results found</p>
            ) : groups && !search.trim() ? (
              <div className="flex flex-col gap-2.5">
                {groups
                  .filter((group) => group.options.length > 0)
                  .map((group, idx) => (
                    <div key={group.name}>
                      {idx > 0 && <div className="-mx-3 mb-2 border-t border-border-default" />}
                      <p className={cn(chromeText.tight, 'mb-1.5 font-medium text-ink3')}>
                        {group.name}
                      </p>
                      <div className="flex flex-col gap-2">
                        {group.options.map((optVal) => {
                          const match = optionByValue.get(optVal);
                          return match ? renderRow(match) : null;
                        })}
                      </div>
                    </div>
                  ))}
              </div>
            ) : (
              <div className="flex flex-col gap-2">{filteredOptions.map(renderRow)}</div>
            )}
          </div>

          <div className="flex items-center justify-end gap-1.5 border-t border-border-default bg-surface-200 px-3 py-2">
            <Btn type="button" size="xs" variant="quiet" onClick={handleClear}>
              {clearButtonText}
            </Btn>
            <Btn type="button" size="xs" variant="primary" onClick={handleSave}>
              {saveButtonText}
            </Btn>
          </div>
        </div>
      )}
    </div>
  );
}
