import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useLayoutEffect,
  useRef,
  type TextareaHTMLAttributes,
} from 'react';
import { cn, INPUT_CLS } from '@linearbits/sdk/ui';

export interface ExpandingTextAreaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  readonly value: string;
  /** Minimum height in pixels (defaults to 40px single-line input height). */
  readonly minHeightPx?: number | undefined;
  /** Optional maximum height in pixels before vertical scrolling kicks in. */
  readonly maxHeightPx?: number | undefined;
}

/**
 * ExpandingTextArea — auto-growing textarea that re-measures on value change
 * and container resize without shrinking below a single-line control height.
 *
 * Adapted from Supabase
 * `packages/ui/src/components/ExpandingTextArea/index.tsx` (Apache-2.0).
 */
export const ExpandingTextArea = forwardRef<HTMLTextAreaElement, ExpandingTextAreaProps>(
  ({ className, value, minHeightPx = 40, maxHeightPx, ...props }, ref) => {
    const innerRef = useRef<HTMLTextAreaElement | null>(null);
    useImperativeHandle(ref, () => innerRef.current as HTMLTextAreaElement, []);

    const resize = useCallback(() => {
      const el = innerRef.current;
      if (!el) return;
      el.style.height = 'auto';
      const raw = Math.max(minHeightPx, el.scrollHeight);
      const next = maxHeightPx !== undefined ? Math.min(raw, maxHeightPx) : raw;
      el.style.height = `${next}px`;
      el.style.overflowY = maxHeightPx !== undefined && raw > maxHeightPx ? 'auto' : 'hidden';
    }, [minHeightPx, maxHeightPx]);

    useLayoutEffect(() => {
      resize();
    }, [value, resize]);

    useEffect(() => {
      const el = innerRef.current;
      if (!el || typeof ResizeObserver === 'undefined') return undefined;
      const observer = new ResizeObserver(resize);
      observer.observe(el);
      return () => observer.disconnect();
    }, [resize]);

    return (
      <textarea
        ref={innerRef}
        rows={1}
        value={value}
        className={cn(INPUT_CLS, 'h-auto resize-none box-border', className)}
        {...props}
      />
    );
  },
);

ExpandingTextArea.displayName = 'ExpandingTextArea';
