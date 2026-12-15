/**
 * The query string with some keys changed: a non-empty value sets its key, an
 * empty one removes it. Every other key is kept.
 */
export function patchParams(
  current: URLSearchParams,
  next: Readonly<Record<string, string>>,
): URLSearchParams {
  const merged = new URLSearchParams(current);
  for (const [key, value] of Object.entries(next)) {
    if (value) merged.set(key, value);
    else merged.delete(key);
  }
  return merged;
}
