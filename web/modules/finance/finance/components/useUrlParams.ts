import { useCallback } from 'react';
import { useSearchParams } from 'react-router-dom';
import { patchParams } from '../lib/params';

export type ParamPatch = (
  next: Readonly<Record<string, string>>,
  how?: { readonly push?: boolean | undefined },
) => void;

/**
 * The screen's query string and a setter that changes only the keys it is
 * given (an empty value removes one). It replaces the history entry, or adds
 * one with `{ push: true }` for a step the back button should undo (a view, a
 * page). The setter changes identity with the query string, as react-router's does.
 */
export function useUrlParams(): readonly [URLSearchParams, ParamPatch] {
  const [params, setParams] = useSearchParams();
  const patch = useCallback<ParamPatch>(
    (next, how) =>
      setParams((current) => patchParams(current, next), { replace: how?.push !== true }),
    [setParams],
  );
  return [params, patch] as const;
}
