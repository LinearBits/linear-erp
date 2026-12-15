import { useState } from 'react';
import { List } from 'lucide-react';
import { chromeText, cn, focusRing, INPUT_CLS, RADIUS_CTRL, TextInput } from '@linearbits/sdk/ui';
import type { ErpFieldOption } from '@erp/kit/entity';

const CUSTOM_SENTINEL = '__erp_custom__';

/**
 * Dropdown `<select>` backed by curated `suggestions` (currencies, timezones,
 * countries, channels, categories) that preserves any non-standard value on
 * existing records and lets users switch to free-text entry via "Other…".
 */
export function SelectOrCustomInput({
  name,
  value,
  suggestions,
  required = false,
  disabled = false,
  placeholder,
  onChange,
  'aria-describedby': describedBy,
  'aria-invalid': invalid,
}: {
  readonly name: string;
  readonly value: string;
  readonly suggestions: readonly ErpFieldOption[];
  readonly required?: boolean | undefined;
  readonly disabled?: boolean | undefined;
  readonly placeholder?: string | undefined;
  readonly onChange: (value: string) => void;
  readonly 'aria-describedby'?: string | undefined;
  readonly 'aria-invalid'?: boolean | undefined;
}) {
  const [customMode, setCustomMode] = useState(false);
  const selectable = suggestions.filter((o) => o.selectable !== false || o.value === value);
  const hasCurrent = value === '' || selectable.some((o) => o.value === value);

  if (customMode && !disabled) {
    return (
      <div className="flex items-center gap-1.5">
        <TextInput
          name={name}
          value={value}
          required={required}
          aria-required={required}
          aria-describedby={describedBy}
          aria-invalid={invalid || undefined}
          placeholder={placeholder ?? 'Enter custom value…'}
          onChange={(e) => onChange(e.target.value)}
          className="min-w-0 flex-1"
        />
        <button
          type="button"
          onClick={() => setCustomMode(false)}
          title="Choose from predefined list"
          className={cn(
            chromeText.xs,
            RADIUS_CTRL,
            focusRing,
            'inline-flex h-9 shrink-0 items-center gap-1 border border-edge bg-panel2 px-2.5 font-medium text-ink2 hover:text-ink',
          )}
        >
          <List aria-hidden="true" className="size-3.5" />
          <span>List</span>
        </button>
      </div>
    );
  }

  return (
    <select
      name={name}
      disabled={disabled}
      required={required}
      aria-required={required}
      aria-describedby={describedBy}
      aria-invalid={invalid || undefined}
      className={cn(INPUT_CLS, 'erp-select')}
      value={value}
      onChange={(e) => {
        if (e.target.value === CUSTOM_SENTINEL) {
          setCustomMode(true);
          return;
        }
        onChange(e.target.value);
      }}
    >
      {required ? (
        <option value="" disabled hidden>
          Choose…
        </option>
      ) : (
        <option value="">—</option>
      )}
      {!hasCurrent && (
        <option value={value}>
          {value}
        </option>
      )}
      {selectable.map((opt) => (
        <option key={opt.value} value={opt.value}>
          {opt.label}
        </option>
      ))}
      {!disabled && <option value={CUSTOM_SENTINEL}>Other…</option>}
    </select>
  );
}
