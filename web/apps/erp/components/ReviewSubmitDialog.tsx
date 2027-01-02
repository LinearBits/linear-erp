import type { ReactNode } from 'react';
import { ArrowRightIcon, MinusIcon, PlusIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { Sheet } from './Sheet';

export interface ReviewDiffItem {
  readonly id?: string | undefined;
  readonly type?: 'add' | 'remove' | 'update' | undefined;
  readonly label: string;
  readonly before?: ReactNode;
  readonly after?: ReactNode;
}

/**
 * Compact before/after diff list (ported from archived linear-erp
 * `RoleChangeDiffSummary` + `ReviewSubmitDialog`). Renders green `+`, red `-`,
 * and `before → after` update rows for role/permission or sensitive edits.
 */
export function ChangeDiffList({
  rows,
  emptyText = 'No changes to apply.',
  className,
}: {
  readonly rows: readonly ReviewDiffItem[];
  readonly emptyText?: string | undefined;
  readonly className?: string | undefined;
}) {
  if (rows.length === 0) {
    return <p className={cn(chromeText.xs, 'text-ink3', className)}>{emptyText}</p>;
  }
  return (
    <ul
      aria-label="Planned changes"
      className={cn(
        'erp-change-list divide-y divide-edge rounded-[var(--radius)] border border-edge bg-panel',
        className,
      )}
    >
      {rows.map((row, index) => {
        const kind = row.type ?? 'update';
        const Icon = kind === 'add' ? PlusIcon : kind === 'remove' ? MinusIcon : ArrowRightIcon;
        return (
          <li
            key={row.id ?? `${row.label}-${index}`}
            className="grid items-center gap-2 px-3 py-2 wrap-anywhere"
          >
            <span
              className={cn(
                chromeText.sm,
                'inline-flex min-w-0 items-center gap-1.5 font-medium text-ink',
              )}
            >
              <Icon
                aria-hidden="true"
                className={cn(
                  'size-3.5 shrink-0',
                  kind === 'add'
                    ? 'text-good'
                    : kind === 'remove'
                      ? 'text-bad'
                      : 'text-[var(--eh-ink)]',
                )}
              />
              <span>{row.label}</span>
            </span>
            <span
              className={cn(
                chromeText.sm,
                'inline-flex min-w-0 flex-wrap items-center gap-1.5 tabular-nums',
              )}
            >
              {row.before !== undefined && (
                <span
                  className={cn(
                    'rounded px-1.5 py-0.5',
                    kind === 'remove'
                      ? 'bg-badbg text-bad line-through'
                      : 'bg-panel2 text-ink2 line-through',
                  )}
                >
                  {row.before}
                </span>
              )}
              {row.before !== undefined && row.after !== undefined && (
                <ArrowRightIcon
                  aria-hidden="true"
                  className="size-3 shrink-0 text-ink3 rtl:-scale-x-100"
                />
              )}
              {row.after !== undefined && (
                <span
                  className={cn(
                    'rounded px-1.5 py-0.5 font-semibold',
                    kind === 'add'
                      ? 'bg-goodbg text-good'
                      : 'bg-[var(--eh-soft)] text-[var(--eh-ink)]',
                  )}
                >
                  {row.after}
                </span>
              )}
            </span>
          </li>
        );
      })}
    </ul>
  );
}

/**
 * Review-and-apply confirmation sheet over a structured before/after diff list
 * (ported from archived linear-erp `ReviewSubmitDialog`).
 */
export function ReviewSubmitDialog({
  open,
  onClose,
  title = 'Review changes',
  description = 'Confirm the following changes before applying them.',
  rows,
  onConfirm,
  isSubmitting = false,
  confirmLabel = 'Apply changes',
  cancelLabel = 'Back',
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly title?: string | undefined;
  readonly description?: string | undefined;
  readonly rows: readonly ReviewDiffItem[];
  readonly onConfirm: () => void | Promise<void>;
  readonly isSubmitting?: boolean | undefined;
  readonly confirmLabel?: string | undefined;
  readonly cancelLabel?: string | undefined;
}) {
  return (
    <Sheet
      open={open}
      onClose={onClose}
      busy={isSubmitting}
      loading={isSubmitting}
      onSubmitShortcut={() => {
        if (!isSubmitting && rows.length > 0) void onConfirm();
      }}
      title={title}
      subtitle={description}
      footer={
        <>
          <Btn variant="quiet" disabled={isSubmitting} onClick={onClose}>
            {cancelLabel}
          </Btn>
          <Btn
            variant="primary"
            loading={isSubmitting}
            disabled={isSubmitting || rows.length === 0}
            onClick={() => void onConfirm()}
          >
            {isSubmitting ? 'Applying…' : confirmLabel}
          </Btn>
        </>
      }
    >
      <ChangeDiffList rows={rows} />
    </Sheet>
  );
}
