import { ErpApiError } from '@erp-platform/api/http';

/**
 * A record the page can do without when this person may not see it: null when
 * the server refuses it. Any other failure stays an error, so what the record
 * would have added is not left out without a word.
 */
export async function readUnlessRefused<T>(read: Promise<T>): Promise<T | null> {
  try {
    return await read;
  } catch (err) {
    if (err instanceof ErpApiError && [401, 403, 404, 410].includes(err.status)) return null;
    throw err;
  }
}
