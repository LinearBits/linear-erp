import { useEffect, useMemo, useState } from 'react';
import { storageKey } from '../shared/storage';
import { isValidZone } from '../epoch/time-extras';
import { TARGETS, type Target } from './cron';

const recentKey = () => storageKey('cron.recent');

/**
 * Recent schedules, restored once after hydration (the server rendered none).
 * A schedule earns a place by surviving 1.5s as valid — long enough to skip
 * every keystroke on the way, short enough to catch what you settled on.
 */
export function useCronRecents({
  mounted,
  valid,
  expression,
  ignore,
}: {
  readonly mounted: boolean;
  readonly valid: boolean;
  readonly expression: string;
  /** The default schedule, which never counts as recent. */
  readonly ignore: string;
}): string[] {
  const [recents, setRecents] = useState<string[]>([]);
  const [recentsLoaded, setRecentsLoaded] = useState(false);

  if (mounted && !recentsLoaded) {
    setRecentsLoaded(true);
    try {
      const stored = JSON.parse(window.localStorage.getItem(recentKey()) ?? '[]');
      if (Array.isArray(stored))
        setRecents(stored.filter((x) => typeof x === 'string').slice(0, 8));
    } catch {
      /* corrupt storage degrades to an empty list */
    }
  }

  useEffect(() => {
    const onStorage = (event: StorageEvent) => {
      if (event.storageArea !== window.localStorage || event.key !== recentKey()) return;
      try {
        const parsed = event.newValue ? JSON.parse(event.newValue) : [];
        if (Array.isArray(parsed)) {
          setRecents(parsed.filter((x): x is string => typeof x === 'string').slice(0, 8));
        }
      } catch {
        setRecents([]);
      }
    };
    window.addEventListener('storage', onStorage);
    return () => window.removeEventListener('storage', onStorage);
  }, []);

  useEffect(() => {
    if (!mounted || !valid || expression === ignore) return;
    const id = window.setTimeout(() => {
      setRecents((current) => {
        const next = [expression, ...current.filter((e) => e !== expression)].slice(0, 8);
        try {
          window.localStorage.setItem(recentKey(), JSON.stringify(next));
        } catch {
          /* private mode: the session list still works */
        }
        return next;
      });
    }, 1500);
    return () => window.clearTimeout(id);
  }, [mounted, valid, expression, ignore]);

  return recents;
}

/**
 * The schedule in the URL hash (a hash keeps the route prerenderable). A shared
 * link is applied once during the first post-hydration render (React's
 * documented adjust-state-during-render pattern): the server rendered the
 * default, so it cannot run in the hydration render itself, and it is not
 * rAF-deferred, because a background tab never fires one and a shared link must
 * restore even when it opens unfocused. Edits are written back after 400ms.
 */
export function useHashState({
  mounted,
  expression,
  target,
  tz,
  onExpression,
  onTarget,
  onTz,
}: {
  readonly mounted: boolean;
  readonly expression: string;
  readonly target: Target;
  readonly tz: string;
  readonly onExpression: (expression: string) => void;
  readonly onTarget: (target: Target) => void;
  readonly onTz: (tz: string) => void;
}): void {
  const fromHash = useMemo(() => {
    if (!mounted) return null;
    const hash = window.location.hash.replace(/^#/, '');
    if (!hash) return null;
    const params = new URLSearchParams(hash);
    const t = params.get('t');
    return {
      e: params.get('e') ?? '',
      t: t && TARGETS.some((x) => x.id === t) ? (t as Target) : null,
      z: params.get('tz') ?? '',
    };
  }, [mounted]);

  const [hashApplied, setHashApplied] = useState(false);
  if (fromHash && !hashApplied) {
    setHashApplied(true);
    if (fromHash.e) onExpression(fromHash.e);
    if (fromHash.t) onTarget(fromHash.t);
    if (fromHash.z && isValidZone(fromHash.z)) onTz(fromHash.z);
  }

  useEffect(() => {
    const id = window.setTimeout(() => {
      const params = new URLSearchParams();
      params.set('e', expression);
      if (target !== 'unix') params.set('t', target);
      if (tz) params.set('tz', tz);
      window.history.replaceState(window.history.state, '', `#${params.toString()}`);
    }, 400);
    return () => window.clearTimeout(id);
  }, [expression, target, tz]);
}
