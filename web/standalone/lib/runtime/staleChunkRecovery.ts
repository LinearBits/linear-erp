import {
  isStaleChunkError,
  reloadOnceForStaleChunk as baseReloadOnceForStaleChunk,
} from '@linearbits/shell-kit/runtime/staleChunkRecovery';

export {
  clearStaleChunkReloadFlag,
  isStaleChunkError,
  isStaleChunkReloadPending,
} from '@linearbits/shell-kit/runtime/staleChunkRecovery';

export function reloadOnceForStaleChunk(errorOrBuildKey?: unknown): boolean {
  if (errorOrBuildKey instanceof Error) {
    if (!isStaleChunkError(errorOrBuildKey)) return false;
    return baseReloadOnceForStaleChunk(errorOrBuildKey.message || 'stale-chunk');
  }
  if (typeof errorOrBuildKey === 'string' || errorOrBuildKey === undefined) {
    return baseReloadOnceForStaleChunk(errorOrBuildKey);
  }
  if (!isStaleChunkError(errorOrBuildKey)) return false;
  return baseReloadOnceForStaleChunk();
}
