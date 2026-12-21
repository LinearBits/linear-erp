import type { DragEvent, ReactNode } from 'react';
import { ArrowDownIcon, ArrowUpIcon, GripVerticalIcon } from 'lucide-react';
import { cn, focusRing } from '@linearbits/sdk/ui';

export interface SortableSectionProps {
  readonly id: string;
  readonly label: string;
  readonly index: number;
  readonly count: number;
  readonly isDragging?: boolean | undefined;
  readonly onMove?: ((fromIndex: number, toIndex: number) => void) | undefined;
  readonly onDragStart?: ((id: string, event: DragEvent<HTMLDivElement>) => void) | undefined;
  readonly onDragOver?: ((id: string, event: DragEvent<HTMLDivElement>) => void) | undefined;
  readonly onDrop?: ((id: string, event: DragEvent<HTMLDivElement>) => void) | undefined;
  readonly onDragEnd?: (() => void) | undefined;
  readonly actions?: ReactNode | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}

/**
 * SortableSection — reorderable report/dashboard/form section wrapper with HTML5
 * drag grip AND accessible keyboard Up/Down move buttons (zero `@dnd-kit` dep).
 *
 * Adapted from Supabase Studio `apps/studio/components/ui/SortableSection.tsx`
 * (Apache-2.0).
 */
export function SortableSection({
  id,
  label,
  index,
  count,
  isDragging = false,
  onMove,
  onDragStart,
  onDragOver,
  onDrop,
  onDragEnd,
  actions,
  className,
  children,
}: SortableSectionProps) {
  const canMoveUp = Boolean(onMove) && index > 0;
  const canMoveDown = Boolean(onMove) && index < count - 1;

  return (
    <div
      data-sortable-id={id}
      draggable={Boolean(onDragStart)}
      onDragStart={onDragStart ? (e) => onDragStart(id, e) : undefined}
      onDragOver={
        onDragOver
          ? (e) => {
              e.preventDefault();
              onDragOver(id, e);
            }
          : undefined
      }
      onDrop={
        onDrop
          ? (e) => {
              e.preventDefault();
              onDrop(id, e);
            }
          : undefined
      }
      onDragEnd={onDragEnd}
      className={cn(
        'group relative flex w-full min-w-0 items-start gap-2 rounded-[var(--radius)] transition-opacity',
        isDragging && 'opacity-60',
        className,
      )}
    >
      <div className="flex shrink-0 flex-col items-center gap-0.5 pt-1">
        {actions}
        <span
          aria-hidden="true"
          className={cn(
            'inline-flex size-6 items-center justify-center rounded text-ink3',
            onDragStart && 'cursor-grab active:cursor-grabbing hover:bg-surface-200 hover:text-ink',
          )}
        >
          <GripVerticalIcon className="size-4" />
        </span>
        {onMove && (
          <div className="flex flex-col gap-0.5 opacity-60 transition-opacity group-hover:opacity-100 focus-within:opacity-100">
            <button
              tabIndex={0}
              type="button"
              disabled={!canMoveUp}
              aria-label={`Move ${label} up`}
              onClick={() => onMove(index, index - 1)}
              className={cn(
                focusRing,
                'inline-flex size-5 items-center justify-center rounded text-ink3 hover:bg-surface-200 hover:text-ink disabled:cursor-not-allowed disabled:opacity-30',
              )}
            >
              <ArrowUpIcon aria-hidden="true" className="size-3" />
            </button>
            <button
              tabIndex={0}
              type="button"
              disabled={!canMoveDown}
              aria-label={`Move ${label} down`}
              onClick={() => onMove(index, index + 1)}
              className={cn(
                focusRing,
                'inline-flex size-5 items-center justify-center rounded text-ink3 hover:bg-surface-200 hover:text-ink disabled:cursor-not-allowed disabled:opacity-30',
              )}
            >
              <ArrowDownIcon aria-hidden="true" className="size-3" />
            </button>
          </div>
        )}
      </div>
      <div className="min-w-0 flex-1">{children}</div>
    </div>
  );
}
