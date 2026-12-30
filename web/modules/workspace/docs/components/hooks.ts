import { useCallback, useEffect, useRef, useState, type RefObject } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useLocation, useNavigate } from 'react-router-dom';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';

type Loaded<T> =
  | { readonly status: 'loading' }
  | { readonly status: 'ready'; readonly value: T }
  | { readonly status: 'error'; readonly retry: () => void };

/**
 * The value `load(key)` resolves to, reloaded when `key` changes. `peek`
 * returns an already-loaded value so a revisit renders without a loading frame.
 */
export function useLoaded<T>(
  key: string,
  load: (key: string) => Promise<T>,
  peek?: (key: string) => { readonly value: T } | undefined,
): Loaded<T> {
  const { queryClient } = useAppRuntime();
  const [attempt, setAttempt] = useState(0);
  const query = useQuery(
    {
      queryKey: ['erp', 'docs', 'loaded', key, attempt],
      queryFn: () => load(key),
      retry: false,
      staleTime: Infinity,
    },
    queryClient,
  );
  const retry = useCallback(() => setAttempt((n) => n + 1), []);
  if (query.isSuccess) return { status: 'ready', value: query.data };
  if (query.isError) return { status: 'error', retry };
  const cached = peek?.(key);
  return cached ? { status: 'ready', value: cached.value } : { status: 'loading' };
}

function prefersReducedMotion(): boolean {
  return window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false;
}

function safeDecode(text: string): string {
  try {
    return decodeURIComponent(text);
  } catch {
    return text;
  }
}

/**
 * In-page anchors: scrolls to the URL hash once the content has rendered, and
 * returns the handler `#` links call (scroll, then record the hash in history).
 * A doc change without a hash starts at the top of `scroller`.
 */
export function useAnchors(
  ready: boolean,
  scroller: RefObject<HTMLElement | null>,
): (id: string) => void {
  const location = useLocation();
  const navigate = useNavigate();
  const clicked = useRef<string | null>(null);
  const hash = safeDecode(location.hash.replace(/^#/, ''));

  useEffect(() => {
    if (!ready) return;
    if (clicked.current !== null && clicked.current === hash) {
      clicked.current = null;
      return;
    }
    if (!hash) {
      scroller.current?.scrollTo({ top: 0 });
      return;
    }
    document.getElementById(hash)?.scrollIntoView({ block: 'start' });
  }, [ready, hash, location.pathname, scroller]);

  return useCallback(
    (id: string) => {
      document.getElementById(id)?.scrollIntoView({
        block: 'start',
        behavior: prefersReducedMotion() ? 'auto' : 'smooth',
      });
      if (id === hash) return;
      clicked.current = id;
      void navigate(
        { pathname: location.pathname, search: location.search, hash: `#${id}` },
        { preventScrollReset: true },
      );
    },
    [hash, location.pathname, location.search, navigate],
  );
}

/** The heading the reader is at: the last one scrolled past the top of `scroller`. */
export function useActiveHeading(
  ids: readonly string[],
  scroller: RefObject<HTMLElement | null>,
): string | undefined {
  const [active, setActive] = useState<string | undefined>(undefined);
  const key = ids.join('\n');
  const hash = safeDecode(useLocation().hash.replace(/^#/, ''));
  useEffect(() => {
    const root = scroller.current;
    if (!root) return undefined;
    const list = key ? key.split('\n') : [];
    const target = list.includes(hash) ? hash : undefined;
    let frame = 0;
    const measure = () => {
      frame = 0;
      if (root.clientHeight === 0) {
        setActive(target ?? list[0]);
        return;
      }
      const top = root.getBoundingClientRect().top + 96;
      let current: string | undefined = list[0];
      for (const id of list) {
        const el = document.getElementById(id);
        if (el && el.getBoundingClientRect().top <= top) current = id;
      }
      if (root.scrollTop > 0 && root.scrollTop + root.clientHeight >= root.scrollHeight - 4) {
        const anchor = target && document.getElementById(target);
        current = anchor && anchor.getBoundingClientRect().top >= top - 100 ? target : list.at(-1);
      }
      setActive(current);
    };
    const onScroll = () => {
      if (!frame) frame = window.requestAnimationFrame(measure);
    };
    measure();
    root.addEventListener('scroll', onScroll, { passive: true });
    return () => {
      root.removeEventListener('scroll', onScroll);
      if (frame) window.cancelAnimationFrame(frame);
    };
  }, [key, scroller, hash]);
  return active;
}
