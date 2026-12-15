import { chromeText, cn } from '@linearbits/sdk/ui';
import type { ErpTone } from '@erp/kit/entity';
import { formatCount } from '@erp/kit/format';

export interface StatusMixPart {
  readonly key: string;
  readonly label: string;
  readonly count: number;
  readonly tone: ErpTone;
}

/**
 * How a set of records splits across statuses: one stacked bar plus a legend.
 * The legend carries the numbers, so the bar itself is decoration.
 */
export function StatusMix({
  parts,
  label,
  legend = true,
  className,
}: {
  readonly parts: readonly StatusMixPart[];
  readonly label: string;
  readonly legend?: boolean;
  readonly className?: string | undefined;
}) {
  const total = parts.reduce((sum, part) => sum + part.count, 0);
  return (
    <div className={cn('flex min-w-0 flex-col gap-1.5', className)}>
      <div
        aria-hidden="true"
        className="erp-mix flex h-1.5 w-full overflow-hidden rounded-full bg-[color-mix(in_oklab,var(--text)_8%,transparent)]"
      >
        {total > 0 &&
          parts
            .filter((part) => part.count > 0)
            .map((part) => (
              <span
                key={part.key}
                data-tone={part.tone}
                style={{ width: `${(part.count / total) * 100}%` }}
                className="h-full first:rounded-l-full last:rounded-r-full"
              />
            ))}
      </div>
      {legend && (
        <ul
          aria-label={label}
          className={cn(chromeText.xs, 'flex flex-wrap gap-x-2.5 gap-y-0.5 text-ink3')}
        >
          {parts.map((part) => (
            <li key={part.key} className="inline-flex items-center gap-1">
              <span
                aria-hidden="true"
                data-tone={part.tone}
                className="erp-dot size-1.5 rounded-full"
              />
              {part.label}
              <span className="font-medium text-ink2 tabular-nums">{formatCount(part.count)}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
