import { lazy, Suspense, useMemo, useState } from 'react';
import { PlusIcon } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS, RADIUS_CTRL } from '@linearbits/sdk/ui';
import type { ErpFieldOption } from '@erp/kit/entity';
import { STANDARD_UNIT_OPTIONS } from '@erp/kit/formDefaults';
import { useErpSession } from '@erp/hooks/useErpSession';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { SelectOrCustomInput } from './SelectOrCustomInput';
import { useCreatableEntitySurface } from './registryContext';

const LazyInlineCreateSheet = lazy(() =>
  import('./InlineCreateSheet').then((m) => ({ default: m.InlineCreateSheet })),
);

/**
 * Dropdown unit-of-measure selector backed by platform-seeded and workspace
 * `UnitOfMeasure` records (falling back to `STANDARD_UNIT_OPTIONS`), storing
 * the unit's `abbreviation` (`unit`, `pc`, `ea`, `kg`, `hr`, …) and offering
 * inline "+ New unit" creation when permitted.
 */
export function UnitValuePicker({
  name = 'unit_of_measure',
  value,
  required = false,
  disabled = false,
  compact = false,
  ariaLabel,
  placeholder,
  onChange,
  'aria-describedby': describedBy,
  'aria-invalid': invalid,
}: {
  readonly name?: string | undefined;
  readonly value: string;
  readonly required?: boolean | undefined;
  readonly disabled?: boolean | undefined;
  /** Compact inline select for line-item tables (omits the "+ New" button). */
  readonly compact?: boolean | undefined;
  readonly ariaLabel?: string | undefined;
  readonly placeholder?: string | undefined;
  readonly onChange: (unitAbbreviation: string) => void;
  readonly 'aria-describedby'?: string | undefined;
  readonly 'aria-invalid'?: boolean | undefined;
}) {
  const [creating, setCreating] = useState(false);
  const session = useErpSession();
  const creatable = useCreatableEntitySurface(!compact && !disabled ? 'UnitOfMeasure' : undefined);
  const units = useErpResource(
    session.status === 'ready' ? 'entity:UnitOfMeasure:options' : null,
    (signal) =>
      listEntities('UnitOfMeasure', {
        size: 100,
        sort: 'name',
        filter: { is_active: true },
        fields: ['id', 'name', 'abbreviation', 'uom_type', 'is_active'],
        countMode: 'pending',
        signal,
      }),
  );

  const mergedOptions: readonly ErpFieldOption[] = useMemo(() => {
    const byValue = new Map<string, ErpFieldOption>();
    for (const item of units.data?.items ?? []) {
      const abbr = typeof item['abbreviation'] === 'string' ? item['abbreviation'].trim() : '';
      const unitName = typeof item['name'] === 'string' ? item['name'].trim() : '';
      if (!abbr) continue;
      byValue.set(abbr, {
        value: abbr,
        label:
          unitName && unitName.toLowerCase() !== abbr.toLowerCase()
            ? `${unitName} (${abbr})`
            : abbr,
      });
    }
    for (const std of STANDARD_UNIT_OPTIONS) {
      if (!byValue.has(std.value)) byValue.set(std.value, std);
    }
    return [...byValue.values()];
  }, [units.data]);

  if (compact) {
    const hasCurrent = value === '' || mergedOptions.some((o) => o.value === value);
    return (
      <select
        name={name}
        aria-label={ariaLabel ?? 'Unit'}
        disabled={disabled}
        required={required}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className={cn(INPUT_CLS, 'erp-select')}
      >
        {required ? (
          <option value="" disabled hidden>
            Choose…
          </option>
        ) : (
          <option value="">—</option>
        )}
        {!hasCurrent && <option value={value}>{value}</option>}
        {mergedOptions.map((opt) => (
          <option key={opt.value} value={opt.value}>
            {opt.value}
          </option>
        ))}
      </select>
    );
  }

  return (
    <div className="flex items-center gap-1.5">
      <div className="min-w-0 flex-1">
        <SelectOrCustomInput
          name={name}
          value={value}
          suggestions={mergedOptions}
          required={required}
          disabled={disabled}
          placeholder={placeholder ?? 'e.g. pc, kg, box, hr'}
          onChange={onChange}
          aria-describedby={describedBy}
          aria-invalid={invalid}
        />
      </div>
      {creatable && !disabled && (
        <button
          tabIndex={0}
          type="button"
          onClick={() => setCreating(true)}
          title="Create custom unit of measure"
          aria-label="New unit of measure"
          className={cn(
            chromeText.xs,
            RADIUS_CTRL,
            focusRing,
            'inline-flex h-9 shrink-0 items-center gap-1 border border-edge bg-panel2 px-2.5 font-medium text-ink2 hover:border-[var(--eh-line)] hover:text-[var(--eh-ink)]',
          )}
        >
          <PlusIcon aria-hidden="true" className="size-3.5" />
          <span className="max-sm:sr-only">New unit</span>
        </button>
      )}
      {creating && creatable && (
        <Suspense
          fallback={
            <span role="status" className="sr-only">
              Loading unit form…
            </span>
          }
        >
          <LazyInlineCreateSheet
            open={creating}
            surface={creatable.surface}
            onClose={() => setCreating(false)}
            onCreated={(record) => {
              const abbr =
                typeof record['abbreviation'] === 'string' && record['abbreviation'].trim()
                  ? record['abbreviation'].trim()
                  : typeof record['name'] === 'string'
                    ? record['name'].trim()
                    : '';
              if (abbr) onChange(abbr);
              setCreating(false);
            }}
          />
        </Suspense>
      )}
    </div>
  );
}
