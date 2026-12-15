import {
  checkZipDirectory as checkSharedZipDirectory,
  inspectZipArchive,
  readZipDirectory as readSharedZipDirectory,
  ZipInspectionError,
  type ZipDirectory,
  type ZipLimits,
} from '@linearbits/shared/zipInspect';

export type { ZipDirectory, ZipLimits };

export const DEFAULT_ZIP_LIMITS: ZipLimits = {
  maxEntries: 512,
  maxTotalBytes: 80 * 1024 * 1024,
  maxEntryBytes: 40 * 1024 * 1024,
  maxRatio: 400,
  ratioFloorBytes: 8 * 1024 * 1024,
};

export class ZipProblem extends Error {
  constructor(message: string) {
    super(message);
    this.name = 'ZipProblem';
  }
}

function toZipProblem(err: unknown): never {
  if (!(err instanceof ZipInspectionError)) throw err;
  switch (err.code) {
    case 'NOT_A_ZIP':
      throw new ZipProblem('That file isn’t a workbook — it doesn’t look like a .xlsx.');
    case 'CORRUPT':
      throw new ZipProblem('That workbook is damaged — part of it is missing.');
    case 'EMPTY':
      throw new ZipProblem('That workbook is empty.');
    case 'TOO_MANY_ENTRIES':
      throw new ZipProblem(
        `That workbook holds ${err.entryCount ?? 'too many'} parts — far more than a price list needs. Save a copy with just the sheet you want.`,
      );
    case 'ENCRYPTED':
      throw new ZipProblem(
        'That workbook is password-protected. Remove the password in Excel, save a copy, then import it.',
      );
    case 'UNSUPPORTED_METHOD':
      throw new ZipProblem(
        'That workbook uses a compression this browser can’t open. Re-save it from Excel as .xlsx and try again.',
      );
    case 'ENTRY_TOO_LARGE':
    case 'TOTAL_TOO_LARGE':
      throw new ZipProblem(
        'That workbook is too big to open here — split it into smaller price lists.',
      );
    case 'RATIO_EXCEEDED':
      throw new ZipProblem('That file expands far more than a workbook should — it wasn’t opened.');
  }
}

/**
 * Parses the central directory. Throws a ZipProblem written for the person
 * who chose the file, never a raw byte-offset error.
 */
export function readZipDirectory(buffer: ArrayBuffer, maxEntries?: number): ZipDirectory {
  try {
    return readSharedZipDirectory(buffer, maxEntries);
  } catch (err) {
    toZipProblem(err);
  }
}

/**
 * Refuses an archive that would cost too much to open, is encrypted, or uses a
 * compression method this app cannot inflate. Runs on the directory alone.
 */
export function checkZipDirectory(
  directory: ZipDirectory,
  limits: ZipLimits = DEFAULT_ZIP_LIMITS,
): void {
  try {
    checkSharedZipDirectory(directory, limits);
  } catch (err) {
    toZipProblem(err);
  }
}

/** Reads and vets a ZIP in one step, checking `maxEntries` before allocating entry records. */
export function inspectZip(
  buffer: ArrayBuffer,
  limits: ZipLimits = DEFAULT_ZIP_LIMITS,
): ZipDirectory {
  try {
    return inspectZipArchive(buffer, limits);
  } catch (err) {
    toZipProblem(err);
  }
}
