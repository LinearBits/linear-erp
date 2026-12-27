import { updateEntity } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';

/**
 * The version a record has now, by the version it had when it last held the
 * same values. Undoing the newer of two edits brings the record back to the
 * older one's values under a new version, and the older one must still undo.
 */
export type CurrentVersions = Map<string, string>;

function currentVersion(versions: CurrentVersions, version: string | undefined) {
  let current = version;
  while (current !== undefined && versions.has(current)) current = versions.get(current);
  return current;
}

const versionOf = (record: Readonly<Record<string, unknown>> | undefined) =>
  typeof record?.['updated_at'] === 'string' ? record['updated_at'] : undefined;

/** Undo and redo of a saved edit, refused once someone else changed the record. */
export function undoableEdit({
  versions = new Map(),
  entity,
  id,
  edited,
  saved,
  before,
  after,
  onWritten,
}: {
  readonly versions: CurrentVersions | undefined;
  readonly entity: string;
  readonly id: string;
  /** The record as it was when the edit started. */
  readonly edited: Readonly<Record<string, unknown>> | undefined;
  /** The record the server answered the edit with. */
  readonly saved: Readonly<Record<string, unknown>> | undefined;
  readonly before: Record<string, unknown>;
  readonly after: Record<string, unknown>;
  readonly onWritten: () => void;
}) {
  const keyOf = (record: typeof saved) => {
    const version = versionOf(record);
    return version && `${entity}:${id}:${version}`;
  };
  const write = async (
    values: Record<string, unknown>,
    from: string | undefined,
    to: string | undefined,
  ) => {
    const prefix = `${entity}:${id}:`;
    try {
      const written = await updateEntity(
        entity,
        id,
        values,
        currentVersion(versions, from)?.slice(prefix.length),
      );
      const version = keyOf(written);
      const known = currentVersion(versions, to);
      if (known && version && known !== version) versions.set(known, version);
    } catch (err) {
      throw err instanceof ErpApiError && err.status === 412
        ? new Error('Someone changed this since, so it was left as it is.')
        : err;
    }
    onWritten();
  };
  return {
    undo: () => write(before, keyOf(saved), keyOf(edited)),
    redo: () => write(after, keyOf(edited), keyOf(saved)),
  };
}
