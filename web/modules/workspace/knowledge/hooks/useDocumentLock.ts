import { useEffect, useState } from 'react';
import { announce } from '@linearbits/sdk/ui';
import { callErpFunction } from '@erp-platform/api/client';

export interface DocumentLock {
  readonly locked: boolean;
  readonly lockedBy?: string | undefined;
  readonly conflict?: string | undefined;
}

interface LockAnswer {
  readonly locked?: boolean;
  readonly locked_by?: string;
  readonly error?: string;
}

const TTL_MINUTES = 10;
/** Under half the lock's life, so a renewal that fails once is tried again before it lapses. */
export const LOCK_RENEW_MS = 4 * 60_000;
export const HELD_ELSEWHERE = 'Someone else is editing this article.';
const NOT_TAKEN = 'The edit lock could not be taken.';

function readLock(res: LockAnswer | null | undefined): DocumentLock {
  if (res?.locked) return { locked: true, lockedBy: res.locked_by };
  const elsewhere = res?.error === 'document_already_locked' || Boolean(res?.locked_by);
  return {
    locked: false,
    lockedBy: res?.locked_by,
    conflict: elsewhere ? HELD_ELSEWHERE : res?.error || NOT_TAKEN,
  };
}

function acquireDocumentLockSession(id: string, onLock: (next: DocumentLock) => void): () => void {
  let cancelled = false;
  let held = false;
  let touched = false;
  let renewedAt = Date.now();
  // `lock` extends a lock this user still holds, takes back one that lapsed
  // unclaimed, and names the holder when someone else took it meanwhile.
  const take = () =>
    callErpFunction<LockAnswer>('documentLocking', {
      action: 'lock',
      document_id: id,
      document_type: 'Document',
      ttl_minutes: TTL_MINUTES,
    });
  const release = () => {
    void callErpFunction('documentLocking', {
      action: 'unlock',
      document_id: id,
      document_type: 'Document',
    }).catch(() => undefined);
  };
  void take()
    .then((res) => {
      const next = readLock(res);
      if (cancelled) {
        if (next.locked) release();
        return;
      }
      held = next.locked;
      onLock(next);
    })
    .catch((err) => {
      if (cancelled) return;
      held = false;
      onLock({ locked: false, conflict: err instanceof Error ? err.message : NOT_TAKEN });
    });
  const renew = () => {
    touched = false;
    renewedAt = Date.now();
    void take()
      .then((res) => {
        const next = readLock(res);
        if (cancelled) {
          if (next.locked) release();
          return;
        }
        if (held && !next.locked) announce(next.conflict ?? HELD_ELSEWHERE, 'assertive');
        held = next.locked;
        onLock(next);
      })
      .catch(() => {
        touched = true;
      });
  };
  const onActivity = () => {
    if (Date.now() - renewedAt >= LOCK_RENEW_MS) renew();
    else touched = true;
  };
  const beat = window.setInterval(() => {
    if (touched) renew();
  }, LOCK_RENEW_MS);
  window.addEventListener('keydown', onActivity);
  window.addEventListener('pointerdown', onActivity);
  return () => {
    cancelled = true;
    window.clearInterval(beat);
    window.removeEventListener('keydown', onActivity);
    window.removeEventListener('pointerdown', onActivity);
    if (held) {
      held = false;
      release();
    }
  };
}

/**
 * Holds the server's 10-minute edit lock on an article while the editor is
 * open (`documentLocking`), renews it while the editor is in use, and lets it
 * go when the editor closes. An editor left untouched lets the lock lapse; the
 * next key or click takes it back, or learns that someone else now holds it.
 */
export function useDocumentLock(id: string, enabled: boolean): DocumentLock | null {
  const [state, setState] = useState<{
    readonly id: string;
    readonly lock: DocumentLock;
  } | null>(null);
  useEffect(() => {
    if (!id || !enabled) return undefined;
    const stop = acquireDocumentLockSession(id, (lock) => setState({ id, lock }));
    return () => {
      stop();
      setState((current) => (current?.id === id ? null : current));
    };
  }, [id, enabled]);
  return id && enabled && state?.id === id ? state.lock : null;
}
