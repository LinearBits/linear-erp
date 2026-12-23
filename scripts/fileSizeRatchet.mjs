export const MAX_PRODUCTION_FILE_LINES = 600;

/**
 * Grandfathered oversized production files under linear-erp/web.
 * Shrink-only ratchet: listed files may shrink toward <=600 LOC but never grow,
 * and net-new >600 LOC files fail scripts/check-arch.mjs.
 */
export const FILE_SIZE_RATCHET = {};
