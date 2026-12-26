import type { ReactNode } from 'react';
import { chromeText, cn, INPUT_CLS } from '@linearbits/sdk/ui';

/**
 * A labelled select that sits on one line with the other toolbar controls.
 * In a toolbar with `print="params"`, a printed page keeps its label and value.
 */
export function ToolbarSelect({
  label,
  value,
  onChange,
  disabled = false,
  className,
  children,
}: {
  readonly label: string;
  readonly value: string | number;
  readonly onChange: (value: string) => void;
  readonly disabled?: boolean | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  return (
    <label
      className={cn(
        chromeText.xs,
        'inline-flex max-w-full min-w-0 items-center gap-2 font-medium text-ink3',
      )}
    >
      <span className="shrink-0">{label}</span>
      <select
        className={cn(INPUT_CLS, 'erp-select w-auto min-w-0 py-1', className)}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        disabled={disabled}
      >
        {children}
      </select>
    </label>
  );
}
