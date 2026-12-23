import type { ReactNode } from 'react';
import { chromeText, cn, EmptyState, focusRing, Skeleton } from '@linearbits/sdk/ui';
import { ErpSection } from '@erp/components/PageKit';
import { LoadFailed } from '@erp/components/HubParts';

interface PickOption {
  readonly id: string;
  readonly label: string;
}

/**
 * A short list to choose one record from before a screen can start (the till
 * a sale is rung on, the register a display faces), with its loading, failed,
 * and empty states. It never folds: it is the whole screen until a pick.
 */
export function PickList({
  id,
  title,
  what,
  options,
  loading,
  error,
  onRetry,
  onPick,
  actions,
  empty,
}: {
  readonly id: string;
  readonly title: string;
  /** What failed to load ("the open tills"). */
  readonly what: string;
  readonly options: readonly PickOption[];
  readonly loading: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
  readonly onPick: (id: string) => void;
  readonly actions?: ReactNode;
  readonly empty: {
    readonly icon: ReactNode;
    readonly title: string;
    readonly hint?: string;
    readonly action?: ReactNode;
  };
}) {
  const waiting = loading && options.length === 0;
  const failed = error !== null && options.length === 0;
  return (
    <ErpSection
      id={id}
      title={title}
      count={waiting || failed ? undefined : options.length}
      collapsible={false}
      landmark
      className="mx-auto w-full max-w-xl"
      actions={actions}
    >
      {error && (
        <LoadFailed bare title={`Could not load ${what}.`} error={error} onRetry={onRetry} />
      )}
      {failed ? null : waiting ? (
        <div className="flex flex-col gap-1.5 p-1.5">
          {[0, 1, 2].map((i) => (
            <Skeleton
              key={i}
              className="h-9 w-full"
              {...(i === 0 ? { ariaLabel: `Loading ${what}` } : {})}
            />
          ))}
        </div>
      ) : options.length === 0 ? (
        <EmptyState
          className="py-8"
          icon={empty.icon}
          title={empty.title}
          {...(empty.hint ? { hint: empty.hint } : {})}
          action={empty.action}
        />
      ) : (
        <ul aria-label={title} className="flex flex-col p-1.5">
          {options.map((option) => (
            <li key={option.id}>
              <button
                tabIndex={0}
                type="button"
                onClick={() => onPick(option.id)}
                className={cn(
                  chromeText.sm,
                  focusRing,
                  'min-h-9 w-full rounded-md px-3 py-2 text-start text-ink hover:bg-panel2',
                )}
              >
                {option.label}
              </button>
            </li>
          ))}
        </ul>
      )}
    </ErpSection>
  );
}
