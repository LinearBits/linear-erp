import { useId, useLayoutEffect, useRef, useState } from 'react';
import { ChevronDownIcon, Undo2Icon } from 'lucide-react';
import { chromeText, cn, focusRing, FormProgressPill, RADIUS_CTRL } from '@linearbits/sdk/ui';
import type { ErpEntityField } from '@erp/kit/entity';
import type { FormDraft } from '@erp/kit/formDraft';
import { rowsSpec } from '@erp/kit/rows';

const action = cn(
  focusRing,
  RADIUS_CTRL,
  'inline-flex min-h-8 items-center gap-1 px-2 font-medium text-ink2 hover:bg-surface-200 hover:text-ink pointer-coarse:min-h-11',
);

export function EntityFormReview({
  fields,
  draft,
  changed,
  onJump,
  onReset,
  onUndo,
}: {
  readonly fields: readonly ErpEntityField[];
  readonly draft: FormDraft;
  readonly changed: readonly ErpEntityField[];
  readonly onJump: (field: ErpEntityField) => void;
  readonly onReset: () => void;
  readonly onUndo: (() => void) | null;
}) {
  const [expanded, setExpanded] = useState(false);
  const listId = useId();
  const reviewButton = useRef<HTMLButtonElement>(null);
  const undoButton = useRef<HTMLButtonElement>(null);
  const restoreFocus = useRef(false);
  useLayoutEffect(() => {
    if (!restoreFocus.current) return;
    restoreFocus.current = false;
    (undoButton.current ?? reviewButton.current)?.focus();
  }, [onUndo]);
  const requiredFields = fields.filter((field) => field.required);
  const missing = requiredFields.filter((field) => {
    const value = String(draft[field.key] ?? '').trim();
    return !value || (rowsSpec(field) && value === '[]');
  });
  const next = missing[0];
  if (!requiredFields.length && !changed.length && !onUndo) return null;
  if (!next && !changed.length && !onUndo && requiredFields.length < 2) return null;
  const hasActions = changed.length > 0 || Boolean(onUndo);
  return (
    <div
      className={cn(
        chromeText.sm,
        hasActions
          ? 'mb-3 rounded-[var(--radius)] border border-border-default bg-surface-75 p-2'
          : 'mb-2.5',
      )}
    >
      <div className="flex flex-wrap items-center justify-between gap-1.5">
        {requiredFields.length > 0 && (
          <FormProgressPill
            completed={requiredFields.length - missing.length}
            total={requiredFields.length}
            nextLabel={next?.label}
            onJumpNext={next ? () => onJump(next) : undefined}
          />
        )}
        {changed.length > 0 && (
          <button
            tabIndex={0}
            type="button"
            ref={reviewButton}
            aria-expanded={expanded}
            aria-controls={listId}
            className={action}
            onClick={() => setExpanded(!expanded)}
          >
            Review changes ({changed.length})
            <ChevronDownIcon
              aria-hidden="true"
              className={cn('size-3.5', expanded && 'rotate-180')}
            />
          </button>
        )}
        {onUndo && (
          <button
            ref={undoButton}
            tabIndex={0}
            type="button"
            className={action}
            onClick={() => {
              restoreFocus.current = true;
              onUndo();
            }}
          >
            <Undo2Icon aria-hidden="true" className="size-3.5" />
            Undo reset
          </button>
        )}
      </div>
      <div id={listId} hidden={!expanded || !changed.length}>
        <div className="mt-1 flex flex-wrap gap-1 border-t border-border-default pt-1">
          {changed.map((field) => (
            <button
              key={field.key}
              tabIndex={0}
              type="button"
              className={cn(action, 'text-accent-text')}
              aria-label={`Go to ${field.label}`}
              onClick={() => onJump(field)}
            >
              {field.label}
            </button>
          ))}
          <button
            tabIndex={0}
            type="button"
            className={action}
            onClick={() => {
              restoreFocus.current = true;
              onReset();
            }}
          >
            Reset all changes
          </button>
        </div>
      </div>
    </div>
  );
}
