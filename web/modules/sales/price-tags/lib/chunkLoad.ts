/**
 * A dynamic import fails this way when the device is offline, or when the
 * deploy this tab loaded has been replaced and its build files are gone. The
 * browser's own message names a hashed build file, which tells the person
 * exporting nothing, so every dynamic import the user can trigger goes
 * through importChunk.
 */
export function isChunkLoadError(error: unknown): boolean {
  if (!(error instanceof Error)) return false;
  return /dynamically imported module|Importing a module script failed|Failed to fetch|ChunkLoadError/i.test(
    `${error.name} ${error.message}`,
  );
}

export const CHUNK_LOAD_MESSAGE =
  'Couldn’t load part of PriceTag Studio — the app may have been updated, or you may be offline.';

/** Runs a dynamic import, restating a load failure in plain English. */
export async function importChunk<T>(load: () => Promise<T>): Promise<T> {
  try {
    return await load();
  } catch (error) {
    if (isChunkLoadError(error)) throw new Error(CHUNK_LOAD_MESSAGE);
    throw error;
  }
}
