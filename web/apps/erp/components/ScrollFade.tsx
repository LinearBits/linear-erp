import {
  forwardRef,
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type CSSProperties,
  type HTMLAttributes,
} from 'react';
import { cn } from '@linearbits/sdk/ui';

const DEFAULT_ACTIVE_SELECTOR =
  '[data-state="active"], [aria-pressed="true"], [aria-selected="true"], [aria-current]:not([aria-current="false"])';

export interface ScrollFadeProps extends HTMLAttributes<HTMLDivElement> {
  /** Selector for the active item kept inside the visible strip when it changes. */
  readonly activeSelector?: string | undefined;
  readonly revealOnResize?: boolean;
  /** Edge fade width in pixels (default 24). */
  readonly fade?: number | undefined;
}

function readEdges(el: HTMLElement): {
  readonly start: boolean;
  readonly end: boolean;
  readonly rtl: boolean;
} {
  const max = el.scrollWidth - el.clientWidth;
  if (max <= 1) return { start: false, end: false, rtl: false };
  const rtl = typeof getComputedStyle === 'function' && getComputedStyle(el).direction === 'rtl';
  const pos = Math.abs(el.scrollLeft);
  return { start: pos > 1, end: pos < max - 1, rtl };
}

function prefersReducedMotion(): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
    : false;
}

function supportsScrollTimeline(): boolean {
  return (
    typeof CSS !== 'undefined' &&
    typeof CSS.supports === 'function' &&
    CSS.supports('animation-timeline', 'scroll()')
  );
}

/**
 * Horizontal overflow strip with pure-CSS scroll-driven edge fades and JS
 * fallback for older engines (ported from archived linear-erp `ScrollFade`
 * + Modern Web Guidance scrollability affordance hints).
 */
export const ScrollFade = forwardRef<HTMLDivElement, ScrollFadeProps>(function ScrollFade(
  {
    className,
    style,
    children,
    activeSelector = DEFAULT_ACTIVE_SELECTOR,
    revealOnResize,
    fade = 24,
    ...props
  },
  forwardedRef,
) {
  const innerRef = useRef<HTMLDivElement | null>(null);
  const [edges, setEdges] = useState({ start: false, end: false, rtl: false });

  const setRef = useCallback(
    (node: HTMLDivElement | null) => {
      innerRef.current = node;
      if (typeof forwardedRef === 'function') forwardedRef(node);
      else if (forwardedRef) forwardedRef.current = node;
    },
    [forwardedRef],
  );

  const update = useCallback(() => {
    const el = innerRef.current;
    if (!el) return;
    const next = readEdges(el);
    setEdges((prev) =>
      prev.start === next.start && prev.end === next.end && prev.rtl === next.rtl ? prev : next,
    );
  }, []);

  const reveal = useCallback(
    (behavior: ScrollBehavior) => {
      const el = innerRef.current;
      if (!el) return;
      const active = el.querySelector<HTMLElement>(activeSelector);
      if (!active) return;
      const box = el.getBoundingClientRect();
      const item = active.getBoundingClientRect();
      let delta = 0;
      if (item.left < box.left) delta = item.left - box.left - fade;
      else if (item.right > box.right) delta = item.right - box.right + fade;
      if (delta === 0) return;
      const left = el.scrollLeft + delta;
      if (typeof el.scrollTo === 'function') el.scrollTo({ left, behavior });
      else el.scrollLeft = left;
    },
    [activeSelector, fade],
  );

  useLayoutEffect(() => {
    reveal('auto');
    update();
  }, [reveal, update]);

  useEffect(() => {
    const el = innerRef.current;
    if (!el) return undefined;
    el.addEventListener('scroll', update, { passive: true });
    const resize =
      typeof ResizeObserver !== 'undefined'
        ? new ResizeObserver(() => {
            if (revealOnResize) reveal('auto');
            update();
          })
        : null;
    resize?.observe(el);
    if (el.firstElementChild) resize?.observe(el.firstElementChild);

    const mutation =
      typeof MutationObserver !== 'undefined'
        ? new MutationObserver(() => {
            reveal(prefersReducedMotion() ? 'auto' : 'smooth');
            update();
          })
        : null;
    mutation?.observe(el, {
      subtree: true,
      childList: true,
      attributes: true,
      attributeFilter: ['data-state', 'aria-pressed', 'aria-selected', 'aria-current'],
    });

    return () => {
      el.removeEventListener('scroll', update);
      resize?.disconnect();
      mutation?.disconnect();
    };
  }, [reveal, revealOnResize, update]);

  const useFallbackMask = !supportsScrollTimeline();
  const fadeLeft = edges.rtl ? edges.end : edges.start;
  const fadeRight = edges.rtl ? edges.start : edges.end;
  const fallbackMask =
    useFallbackMask && (fadeLeft || fadeRight)
      ? `linear-gradient(to right, ${fadeLeft ? `transparent, #000 ${fade}px` : '#000'}, ${
          fadeRight ? `#000 calc(100% - ${fade}px), transparent` : '#000'
        })`
      : undefined;

  return (
    <div
      ref={setRef}
      data-slot="scroll-fade"
      data-scroll-start={edges.start ? '' : undefined}
      data-scroll-end={edges.end ? '' : undefined}
      className={cn(
        'erp-scroll-fade flex min-w-0 max-w-full overflow-x-auto overflow-y-hidden overscroll-x-contain touch-pan-x',
        className,
      )}
      style={{
        ...style,
        ...({ '--erp-fade-size': `${fade}px` } as CSSProperties),
        ...(fallbackMask ? { maskImage: fallbackMask, WebkitMaskImage: fallbackMask } : {}),
      }}
      {...props}
    >
      {children}
    </div>
  );
});
