/** A copy of `params` with `patch` applied: a `null` value removes its key. */
export function patchParams(
  params: URLSearchParams,
  patch: Readonly<Record<string, string | null>>,
): URLSearchParams {
  const next = new URLSearchParams(params);
  for (const [key, value] of Object.entries(patch)) {
    if (value === null) next.delete(key);
    else next.set(key, value);
  }
  return next;
}
