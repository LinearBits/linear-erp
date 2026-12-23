import { DownloadIcon, Trash2Icon, XIcon } from 'lucide-react';
import { nounInSentence } from '@erp/kit/entity';
import { Btn, chromeText, cn, focusRing, ProgressRingSvg, RADIUS_SHELL } from '@linearbits/sdk/ui';
import type { ErpEntityAction } from '@erp/kit/entity';

/**
 * Compact floating dock over the list while rows are ticked: clustered
 * lifecycle actions, CSV export, delete, and selection clear.
 */
export function EntityBulkBar({
  count,
  noun,
  actions,
  canDelete,
  busy,
  onAction,
  onDelete,
  onExport,
  onClear,
}: {
  readonly count: number;
  readonly noun: string;
  readonly actions: readonly ErpEntityAction[];
  readonly canDelete: boolean;
  /** "Approving 3 of 8…" while a bulk step runs. */
  readonly busy: string | null;
  readonly onAction: (action: ErpEntityAction) => void;
  readonly onDelete: () => void;
  readonly onExport: () => void;
  readonly onClear: () => void;
}) {
  if (count === 0) return null;
  return (
    <div
      role="toolbar"
      aria-label={`Bulk actions for ${count} selected`}
      className={cn(
        RADIUS_SHELL,
        'erp-bulk sticky bottom-2.5 z-20 mx-auto mt-2 flex w-fit max-w-full flex-wrap items-center gap-1 border border-border-overlay bg-overlay/95 px-2 py-1 shadow-theme-lg backdrop-blur-md',
      )}
    >
      <span
        className={cn(
          chromeText.xs,
          'inline-flex items-center gap-1.5 rounded-full [background:var(--eh-grad)] px-2 py-0.5 font-semibold text-[var(--eh-contrast)] tabular-nums',
        )}
        aria-live="polite"
      >
        <ProgressRingSvg
          value={busy ? 60 : 100}
          max={100}
          size={14}
          strokeWidth={2.2}
          tone="good"
          className={busy ? 'animate-spin motion-reduce:animate-none' : undefined}
        />
        {count} {count === 1 ? nounInSentence(noun) : 'selected'}
      </span>
      {busy ? (
        <span className={cn(chromeText.xs, 'px-1.5 font-medium text-ink2')} aria-live="polite">
          {busy}
        </span>
      ) : (
        <div className="inline-flex flex-wrap items-center gap-0.5 rounded-lg border border-border-default bg-surface-75 p-0.5">
          {actions.map((action) => (
            <Btn
              key={action.id}
              size="xs"
              variant={action.danger ? 'danger' : 'ghost'}
              onClick={() => onAction(action)}
            >
              {action.label}
            </Btn>
          ))}
          <Btn
            size="xs"
            variant="ghost"
            icon={<DownloadIcon className="size-3" />}
            onClick={onExport}
          >
            CSV
          </Btn>
          {canDelete && (
            <Btn
              size="xs"
              variant="danger"
              icon={<Trash2Icon className="size-3" />}
              onClick={onDelete}
            >
              Delete
            </Btn>
          )}
        </div>
      )}
      <button
        tabIndex={0}
        type="button"
        onClick={onClear}
        disabled={busy !== null}
        aria-label="Clear the selection"
        className={cn(
          focusRing,
          'grid size-6 place-items-center rounded text-ink3 hover:bg-surface-200 hover:text-ink disabled:opacity-50 pointer-coarse:size-11',
        )}
      >
        <XIcon aria-hidden="true" className="size-3.5" />
      </button>
    </div>
  );
}
