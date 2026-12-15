import { useEffect, useRef, useState, type MouseEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { Chip, useToast } from '@linearbits/sdk/ui';
import { guestInviteUrl } from '../lib/links';

/** A room's state as a chip: live, or ended. */
export function SessionStatusChip({ live }: { readonly live: boolean }) {
  return (
    <Chip tone={live ? 'good' : 'muted'} icon={null}>
      {live ? 'Live' : 'Ended'}
    </Chip>
  );
}

/**
 * Click handlers for in-app links that leave a screen holding unsaved edits: a
 * plain click waits for `guard` (which asks first while there are edits); a
 * modified click (new tab or window) goes through untouched.
 */
export function useGuardedLink(
  guard: ((leave: () => void) => void) | undefined,
): (to: string) => ((event: MouseEvent<HTMLAnchorElement>) => void) | undefined {
  const navigate = useNavigate();
  return (to) =>
    guard
      ? (event) => {
          const modified = event.metaKey || event.ctrlKey || event.shiftKey || event.altKey;
          if (event.button !== 0 || modified) return;
          event.preventDefault();
          guard(() => void navigate(to));
        }
      : undefined;
}

const COPIED_MS = 2000;

/**
 * Copies a room's candidate guest link; `copied` stays true for a moment after,
 * and only while the link is the one copied (a rotated link reads as not copied).
 */
export function useCopyGuestLink(token: string): {
  readonly copied: boolean;
  readonly copy: () => void;
} {
  const toast = useToast();
  const [copiedToken, setCopiedToken] = useState<string | null>(null);
  const mounted = useRef(true);
  const timer = useRef<number | null>(null);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      if (timer.current !== null) window.clearTimeout(timer.current);
      timer.current = null;
    };
  }, []);

  const copy = () => {
    const url = guestInviteUrl(token);
    if (!url) return;
    if (!navigator.clipboard?.writeText) {
      toast.push('Could not copy guest link.', 'error');
      return;
    }
    void navigator.clipboard.writeText(url).then(
      () => {
        if (!mounted.current) return;
        setCopiedToken(token);
        toast.push('Candidate guest link copied.', 'success');
        if (timer.current !== null) window.clearTimeout(timer.current);
        timer.current = window.setTimeout(() => {
          timer.current = null;
          if (mounted.current) setCopiedToken(null);
        }, COPIED_MS);
      },
      () => {
        if (mounted.current) toast.push('Could not copy guest link.', 'error');
      },
    );
  };

  return { copied: copiedToken !== null && copiedToken === token, copy };
}
