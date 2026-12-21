import {
  Children,
  forwardRef,
  useEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type HTMLAttributes,
  type KeyboardEventHandler,
  type ReactNode,
  type WheelEventHandler,
} from 'react';
import { ChevronLeftIcon, ChevronRightIcon } from 'lucide-react';
import { cn, focusRing } from '@linearbits/sdk/ui';

export interface RowCarouselProps extends HTMLAttributes<HTMLDivElement> {
  /** Maximum number of columns visible simultaneously. */
  readonly maxColumns: number;
  /** Minimum pixel width per item before reducing visible column count. */
  readonly minWidth: number;
  /** Gap between items in pixels. Defaults to 16. */
  readonly gap?: number | undefined;
  /** Render floating previous/next chevron buttons. Defaults to true. */
  readonly showArrows?: boolean | undefined;
  readonly ariaLabel?: string | undefined;
  readonly children: ReactNode;
}

export function resolveColumnsForWidth({
  width,
  maxColumns,
  minWidth,
  gap,
}: {
  width: number;
  maxColumns: number;
  minWidth: number;
  gap: number;
}): number {
  const denom = minWidth + gap;
  if (denom <= 0 || width <= 0) return Math.max(1, maxColumns);
  const fitted = Math.floor((width + gap) / denom);
  return Math.max(1, Math.min(maxColumns, fitted));
}

/**
 * RowCarousel — responsive horizontally scrollable card row with ResizeObserver
 * column fitting, horizontal wheel-intent filtering, and ArrowLeft/ArrowRight
 * keyboard navigation.
 *
 * Adapted from Supabase `packages/ui-patterns/src/Row/index.tsx` (Apache-2.0).
 */
export const RowCarousel = forwardRef<HTMLDivElement, RowCarouselProps>(
  (
    {
      maxColumns,
      minWidth,
      gap = 16,
      showArrows = true,
      ariaLabel = 'Horizontally scrollable content',
      children,
      className,
      ...rest
    },
    ref,
  ) => {
    const viewportRef = useRef<HTMLDivElement>(null);
    const items = useMemo(() => Children.toArray(children), [children]);
    const [measuredWidth, setMeasuredWidth] = useState<number | null>(null);
    const [scrollPos, setScrollPos] = useState(0);

    useEffect(() => {
      const node = viewportRef.current;
      if (!node || typeof ResizeObserver === 'undefined') return undefined;
      const update = () => setMeasuredWidth(node.getBoundingClientRect().width);
      update();
      const observer = new ResizeObserver(update);
      observer.observe(node);
      return () => observer.disconnect();
    }, []);

    const columnCount = useMemo(
      () =>
        resolveColumnsForWidth({
          width: measuredWidth ?? 0,
          maxColumns,
          minWidth,
          gap,
        }),
      [measuredWidth, maxColumns, minWidth, gap],
    );

    const maxScroll = useMemo(() => {
      if (measuredWidth === null || measuredWidth <= 0) return 0;
      const colWidth = (measuredWidth - (columnCount - 1) * gap) / columnCount;
      const totalWidth = items.length * colWidth + Math.max(0, items.length - 1) * gap;
      return Math.max(0, totalWidth - measuredWidth);
    }, [measuredWidth, columnCount, gap, items.length]);

    useEffect(() => {
      setScrollPos((prev) => Math.min(prev, maxScroll));
    }, [maxScroll]);

    const scrollByStep = (direction: -1 | 1) => {
      const width = measuredWidth ?? viewportRef.current?.getBoundingClientRect().width ?? 0;
      if (width <= 0) return;
      const colWidth = (width - (columnCount - 1) * gap) / columnCount;
      const step = colWidth + gap;
      setScrollPos((prev) => Math.max(0, Math.min(maxScroll, prev + direction * step)));
    };

    const handleWheel: WheelEventHandler<HTMLDivElement> = (event) => {
      if (Math.abs(event.deltaX) <= Math.abs(event.deltaY)) return;
      setScrollPos((prev) => Math.max(0, Math.min(maxScroll, prev + event.deltaX)));
    };

    const handleKeyDown: KeyboardEventHandler<HTMLDivElement> = (event) => {
      if (event.key === 'ArrowLeft' && scrollPos > 0) {
        event.preventDefault();
        scrollByStep(-1);
      } else if (event.key === 'ArrowRight' && scrollPos < maxScroll) {
        event.preventDefault();
        scrollByStep(1);
      }
    };

    const canScrollLeft = scrollPos > 0;
    const canScrollRight = scrollPos < maxScroll && items.length > columnCount;

    return (
      <div ref={ref} className={cn('relative w-full', className)} {...rest}>
        {showArrows && canScrollLeft && (
          <button
            tabIndex={0}
            type="button"
            aria-label="Scroll left"
            onClick={() => scrollByStep(-1)}
            className={cn(
              focusRing,
              'absolute start-1 top-1/2 z-10 inline-flex size-8 -translate-y-1/2 items-center justify-center rounded-full border border-border-default bg-overlay text-ink shadow-theme-sm transition-colors hover:bg-surface-200',
            )}
          >
            <ChevronLeftIcon aria-hidden="true" className="size-4" />
          </button>
        )}

        {showArrows && canScrollRight && (
          <button
            tabIndex={0}
            type="button"
            aria-label="Scroll right"
            onClick={() => scrollByStep(1)}
            className={cn(
              focusRing,
              'absolute end-1 top-1/2 z-10 inline-flex size-8 -translate-y-1/2 items-center justify-center rounded-full border border-border-default bg-overlay text-ink shadow-theme-sm transition-colors hover:bg-surface-200',
            )}
          >
            <ChevronRightIcon aria-hidden="true" className="size-4" />
          </button>
        )}

        <div
          ref={viewportRef}
          role="region"
          aria-roledescription="carousel"
          aria-label={ariaLabel}
          tabIndex={0}
          onWheel={handleWheel}
          onKeyDown={handleKeyDown}
          className={cn(focusRing, 'w-full overflow-hidden rounded-[var(--radius)]')}
          style={{ overscrollBehaviorX: 'contain' }}
        >
          <div
            className="flex min-w-full items-stretch transition-transform duration-300 ease-out motion-reduce:transition-none"
            style={
              {
                gap: `${gap}px`,
                '--col-width': `calc((100% - ${(columnCount - 1) * gap}px) / ${columnCount})`,
                transform: `translate3d(-${scrollPos}px, 0, 0)`,
              } as CSSProperties
            }
          >
            {items.map((child, idx) => (
              <div key={idx} className="shrink-0" style={{ width: 'var(--col-width)' }}>
                {child}
              </div>
            ))}
          </div>
        </div>
      </div>
    );
  },
);

RowCarousel.displayName = 'RowCarousel';
