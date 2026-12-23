import { cn, INPUT_CLS } from '@linearbits/sdk/ui';
import { costCenterGroups, type CostCenterRef } from '../lib/costCenterOptions';

/** Chooses a cost center, or none (`emptyLabel` says what then happens). */
export function CostCenterSelect({
  centers,
  value,
  onChange,
  emptyLabel = 'None',
  disabled = false,
  'aria-label': ariaLabel,
}: {
  readonly centers: readonly CostCenterRef[];
  readonly value: string;
  readonly onChange: (id: string) => void;
  readonly emptyLabel?: string | undefined;
  readonly disabled?: boolean | undefined;
  readonly 'aria-label'?: string | undefined;
}) {
  const chosen = centers.find((c) => c.id === value);
  return (
    <select
      aria-label={ariaLabel}
      className={cn(INPUT_CLS, 'erp-select')}
      value={value}
      disabled={disabled}
      onChange={(event) => onChange(event.target.value)}
    >
      <option value="">{emptyLabel}</option>
      {costCenterGroups(centers).map((group) => (
        <optgroup key={group.label} label={group.label}>
          {group.centers.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </optgroup>
      ))}
      {value && !chosen?.active && (
        <option value={value}>
          {chosen ? `${chosen.name} (inactive)` : 'Unknown cost center'}
        </option>
      )}
    </select>
  );
}
