/** Where a panel's read stands: loading its first answer, or failed with a way to try again. */
export interface ReadState {
  readonly loading: boolean;
  readonly error: string | null;
  readonly onRetry: () => void;
}

/**
 * A resource's read state for a panel. It counts as loading or failed only
 * until its first answer, so a reload keeps the figures already on screen; the
 * page says when one failed.
 */
export function readStateOf(resource: {
  readonly data: unknown;
  readonly loading: boolean;
  readonly error: string | null;
  readonly reload: () => void;
}): ReadState {
  return {
    loading: resource.loading && resource.data === undefined,
    error: resource.data === undefined ? resource.error : null,
    onRetry: resource.reload,
  };
}
