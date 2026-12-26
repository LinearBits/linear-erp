import { MinusIcon, PlusIcon } from 'lucide-react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import { humanize } from '@erp/kit/entity';

interface GrantLine {
  readonly resource: string;
  readonly label: string;
  readonly actions: readonly string[];
}

/** "Full access" for a whole-area grant, else the action's name. */
function actionLabel(action: string): string {
  return action === 'all' ? 'Full access' : humanize(action);
}

/**
 * One row per area a role or template grants, with a chip per action. A
 * `change` list marks each row as added or left out.
 */
export function GrantList({
  lines,
  change,
  label,
}: {
  readonly lines: readonly GrantLine[];
  readonly change?: 'added' | 'removed' | undefined;
  readonly label?: string | undefined;
}) {
  const Icon = change === 'added' ? PlusIcon : change === 'removed' ? MinusIcon : null;
  const changeTone = change === 'added' ? 'good' : 'bad';
  return (
    <ul
      aria-label={label}
      className="m-0 flex list-none flex-col divide-y divide-edge rounded-[var(--radius)] border border-edge p-0"
    >
      {lines.map((line) => (
        <li
          key={line.resource}
          className="flex flex-wrap items-center gap-2 px-[var(--erp-cell-x,0.75rem)] py-[var(--erp-cell-y,0.375rem)]"
        >
          {Icon && (
            <Icon
              aria-hidden="true"
              className={cn('size-3.5 shrink-0', change === 'added' ? 'text-good' : 'text-bad')}
            />
          )}
          <span className={cn(chromeText.sm, 'min-w-[8rem] flex-1 text-ink')}>{line.label}</span>
          <span className="flex flex-wrap gap-1">
            {line.actions.map((action) => (
              <Chip
                key={action}
                tone={change ? changeTone : action === 'all' ? 'good' : 'default'}
                icon={null}
              >
                {actionLabel(action)}
              </Chip>
            ))}
          </span>
        </li>
      ))}
    </ul>
  );
}
