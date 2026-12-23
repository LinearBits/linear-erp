import { useEffect } from 'react';
import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { isTypingTarget } from './pageKeys';

/** Derives prev/next pagination callbacks for an open record inside a loaded list. */
export function buildSheetPagination(
  rows: readonly ErpRecord[],
  openRecord: ErpRecord | null,
  onStep: (target: ErpRecord) => void,
): {
  readonly currentIndex: number;
  readonly total: number;
  readonly onPrev: () => void;
  readonly onNext: () => void;
} | null {
  if (!openRecord || typeof openRecord.id !== 'string' || rows.length < 2) return null;
  const currentIndex = rows.findIndex((row) => row.id === openRecord.id);
  if (currentIndex < 0) return null;
  return {
    currentIndex,
    total: rows.length,
    onPrev: () => {
      const target = rows[currentIndex - 1];
      if (target) onStep(target);
    },
    onNext: () => {
      const target = rows[currentIndex + 1];
      if (target) onStep(target);
    },
  };
}

export interface EditPaginationBarProps {
  /** Zero-based index of the active record in the list (`-1` hides the bar). */
  readonly currentIndex: number;
  readonly total: number;
  readonly onPrev: () => void;
  readonly onNext: () => void;
  /** Enables `Alt+ArrowLeft` and `Alt+ArrowRight` keyboard stepping while open. */
  readonly keyboardShortcuts?: boolean | undefined;
  readonly disabled?: boolean | undefined;
  readonly className?: string | undefined;
}

/**
 * Compact prev/next record stepper for detail and edit sheets (`← 3 / 42 →`),
 * ported from archived linear-erp `EditPaginationBar`. Lets reviewers flip
 * through records sequentially without closing and reopening the sheet.
 */
export function EditPaginationBar({
  currentIndex,
  total,
  onPrev,
  onNext,
  keyboardShortcuts = true,
  disabled = false,
  className,
}: EditPaginationBarProps) {
  const valid = currentIndex >= 0 && total > 1;
  const hasPrev = valid && currentIndex > 0;
  const hasNext = valid && currentIndex < total - 1;

  useEffect(() => {
    if (!valid || !keyboardShortcuts || disabled) return undefined;
    const onKeyDown = (event: KeyboardEvent) => {
      if (!event.altKey || event.metaKey || event.ctrlKey || event.shiftKey) return;
      if (isTypingTarget(event.target)) return;
      if (event.key === 'ArrowLeft' && hasPrev) {
        event.preventDefault();
        onPrev();
      } else if (event.key === 'ArrowRight' && hasNext) {
        event.preventDefault();
        onNext();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [valid, keyboardShortcuts, disabled, hasPrev, hasNext, onPrev, onNext]);

  if (!valid) return null;

  const btnClass = cn(
    focusRing,
    RADIUS_CTRL,
    'grid size-6 place-items-center text-ink2 hover:bg-panel hover:text-ink disabled:cursor-not-allowed disabled:opacity-40 pointer-coarse:size-9',
  );

  return (
    <div
      role="navigation"
      aria-label="Record pagination"
      className={cn(
        'inline-flex items-center gap-0.5 rounded-md border border-edge/80 bg-panel2/60 p-0.5',
        className,
      )}
    >
      <button
        tabIndex={disabled || !hasPrev ? -1 : 0}
        type="button"
        aria-label="Previous record"
        title="Previous record (Alt+←)"
        aria-keyshortcuts="Alt+ArrowLeft"
        disabled={disabled || !hasPrev}
        onClick={onPrev}
        className={btnClass}
      >
        <ChevronLeftIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
      </button>
      <span
        className={cn(chromeText.xs, 'px-1.5 font-medium text-ink2 tabular-nums')}
        aria-live="polite"
      >
        {currentIndex + 1} / {total}
      </span>
      <button
        tabIndex={disabled || !hasNext ? -1 : 0}
        type="button"
        aria-label="Next record"
        title="Next record (Alt+→)"
        aria-keyshortcuts="Alt+ArrowRight"
        disabled={disabled || !hasNext}
        onClick={onNext}
        className={btnClass}
      >
        <ChevronRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />
      </button>
    </div>
  );
}
