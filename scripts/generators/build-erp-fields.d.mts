export interface ErpFieldMetadata {
  readonly filter_fields?: Readonly<Record<string, readonly string[]>>;
  readonly sort_fields?: Readonly<Record<string, readonly string[]>>;
  readonly entity_suites?: Readonly<Record<string, string>>;
}

export interface ErpSuiteFieldSplit {
  readonly filter: Readonly<Record<string, readonly string[]>>;
  readonly sort: Readonly<Record<string, readonly string[]>>;
}

export const FIELDS_DIR: string;
export const DEFAULT_FILTER_FIELDS: readonly string[];
export const DEFAULT_SORT_FIELDS: readonly string[];
export function splitBySuite(metadata: ErpFieldMetadata): Record<string, ErpSuiteFieldSplit>;
export function buildErpFieldFiles(metadata: ErpFieldMetadata): Promise<Record<string, string>>;
