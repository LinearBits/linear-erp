export type ParamPatch = Readonly<Record<string, string | null>>;

/** A copy of `params` with `patch` applied; `null` or '' removes the key. */
export function withParams(params: URLSearchParams, patch: ParamPatch): URLSearchParams {
  const next = new URLSearchParams(params);
  for (const [key, value] of Object.entries(patch)) {
    if (value === null || value === '') next.delete(key);
    else next.set(key, value);
  }
  return next;
}
