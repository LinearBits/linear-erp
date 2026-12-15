import { erpModulePath } from '@erp/erpPaths';
import type { ErpResource } from '@erp-platform/api/useErpResource';

/**
 * Whether the workspace runs any of `codes`. No codes, or no list of enabled
 * modules yet (or an empty one), counts as yes, as the bootstrap does.
 */
export function modulesOn(
  enabled: ReadonlySet<string> | undefined,
  codes: readonly string[],
): boolean {
  return codes.length === 0 || !enabled || enabled.size === 0 || codes.some((c) => enabled.has(c));
}

/** The open company's profile record, or the companies list without one. */
export function companyProfilePath(companyId: string | undefined): string {
  const list = erpModulePath('settings', 'companies');
  return companyId ? `${list}?record=${encodeURIComponent(companyId)}` : list;
}

/** A thrown error's message, or `fallback` when it has none. */
export function errorText(err: unknown, fallback: string): string {
  return err instanceof Error && err.message ? err.message : fallback;
}

/** Whether a failed read was refused (the viewer may not make it) rather than broken. */
export function isRefused(status: number | null | undefined): boolean {
  return status === 401 || status === 403;
}

/** A summary tile's hint when its figure could not be read: a refused read is "No access". */
export function unreadableHint(status: number | null | undefined): string {
  return isRefused(status) ? 'No access' : 'Could not load';
}

/**
 * The read times a page's "Updated …" waits for (pass only the reads that are
 * switched on): a refused read never lands, so it is left out rather than
 * hiding the time for good, also while a reload of it is in flight.
 */
export function readTimes(
  reads: readonly Pick<ErpResource<unknown>, 'updatedAt' | 'errorStatus' | 'lastErrorStatus'>[],
): (number | null | undefined)[] {
  return reads
    .filter((read) => !isRefused(read.errorStatus ?? read.lastErrorStatus))
    .map((read) => read.updatedAt);
}
