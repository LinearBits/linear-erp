import { createContext } from 'react';

/**
 * Opens the ERP Catalog import; `onImported` gets the result line. Null where
 * the workspace has no Catalog (or the viewer may not read it), so the
 * products panel hides the action.
 */
export type CatalogImportRequest = (onImported: (notice: string) => void) => void;

export const CatalogImportContext = createContext<CatalogImportRequest | null>(null);
