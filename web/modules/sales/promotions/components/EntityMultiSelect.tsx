import { useId, useState } from 'react';
import { XIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { labelFields, pickRecordLabel } from '@erp/kit/entity';
import { UNAVAILABLE_LABEL } from '@erp/hooks/useRefLabels';
import { fetchEntitiesById } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { RefPicker } from '@erp/components/RefPicker';

/**
 * Several records of one entity (linear-erp `PromotionEntityMultiSelect`):
 * the chosen ones as removable chips, and a search to add another. Names
 * come from one batched read; an id the viewer cannot read stays an id. A
 * failed save's `error` shows under the search and marks it invalid.
 */
export function EntityMultiSelect({
  entity,
  label,
  value,
  onChange,
  placeholder,
  disabled = false,
  error,
}: {
  readonly entity: string;
  readonly label: string;
  readonly value: readonly string[];
  readonly onChange: (ids: readonly string[]) => void;
  readonly placeholder?: string | undefined;
  readonly disabled?: boolean;
  readonly error?: string | undefined;
}) {
  const [picker, setPicker] = useState(0);
  const errorId = useId();
  const sorted = [...value].sort();
  const names = useErpResource(
    sorted.length ? `refs:promotions-targets:${entity}:${sorted.join(',')}` : null,
    async (signal) => {
      const map = new Map<string, string>();
      for (const record of await fetchEntitiesById(entity, sorted, signal, labelFields(entity))) {
        if (typeof record.id === 'string') map.set(record.id, pickRecordLabel(record));
      }
      return map as ReadonlyMap<string, string>;
    },
  );
  return (
    <div className="flex flex-col gap-1.5">
      {value.length > 0 ? (
        <ul aria-label={`Chosen ${label.toLowerCase()}`} className="flex flex-wrap gap-1">
          {value.map((id) => {
            const name = names.data?.get(id) ?? (names.loading ? '…' : UNAVAILABLE_LABEL);
            return (
              <li
                key={id}
                className={cn(
                  chromeText.xs,
                  'inline-flex max-w-full items-center gap-1 rounded-full border border-[var(--eh-line)] bg-[var(--eh-soft)] py-0.5 ps-2 pe-0.5 text-[var(--eh-ink)]',
                )}
              >
                <span className="truncate">{name}</span>
                <button
                  tabIndex={disabled ? -1 : 0}
                  type="button"
                  disabled={disabled}
                  aria-label={`Remove ${name}`}
                  onClick={() => onChange(value.filter((v) => v !== id))}
                  className={cn(
                    focusRing,
                    'grid size-4 place-items-center rounded-full hover:bg-panel',
                  )}
                >
                  <XIcon aria-hidden="true" className="size-3" />
                </button>
              </li>
            );
          })}
        </ul>
      ) : (
        <p className={cn(chromeText.xs, 'text-ink3')}>{`No ${label.toLowerCase()} chosen yet.`}</p>
      )}
      {names.error && (
        <div className="flex flex-wrap items-center gap-2" role="status">
          <span className={cn(chromeText.xs, 'text-ink3')}>
            {`Could not load ${label.toLowerCase()} names; showing IDs.`}
          </span>
          <button
            tabIndex={0}
            type="button"
            onClick={names.reload}
            className={cn(chromeText.xs, focusRing, 'rounded font-medium text-accent underline')}
          >
            Retry
          </button>
        </div>
      )}
      {!disabled && (
        <RefPicker
          key={picker}
          entity={entity}
          name={`add-${entity}`}
          label={`Add ${label.toLowerCase()}`}
          value=""
          placeholder={placeholder}
          {...(error ? { 'aria-describedby': errorId, 'aria-invalid': true } : {})}
          onChange={(id) => {
            if (id && !value.includes(id)) onChange([...value, id]);
            // A fresh picker after each pick, so the search box empties.
            setPicker((n) => n + 1);
          }}
        />
      )}
      {error && (
        <p id={errorId} role="alert" className={cn(chromeText.xs, 'font-medium text-bad')}>
          {error}
        </p>
      )}
    </div>
  );
}
