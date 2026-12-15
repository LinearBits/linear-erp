/** A thrown value's message, or `fallback` when it carries none. */
export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}
