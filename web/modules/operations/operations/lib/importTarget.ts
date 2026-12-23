type ImportFieldType = 'text' | 'email' | 'number' | 'integer' | 'date';

export interface ImportField {
  readonly key: string;
  readonly label: string;
  readonly type: ImportFieldType;
  readonly required?: boolean | undefined;
  /** Other header names that mean this field (lowercase, words). */
  readonly aliases?: readonly string[] | undefined;
  readonly example?: string | undefined;
}

export interface ImportTarget {
  readonly id: string;
  readonly entity: string;
  readonly label: string;
  /** One record, lower case, for counts ("1 customer imported"). */
  readonly one: string;
  readonly description: string;
  /** Permission resource; the import needs `<resource>:create`. */
  readonly resource: string;
  /** ERP backend module codes, any one enabled. */
  readonly backendModules: readonly string[];
  /** The ERP screen that lists the records: module id and surface id. */
  readonly list: readonly [module: string, surface: string];
  readonly fields: readonly ImportField[];
  /** Fields that can tell a record is already there, best first; the server allows these. */
  readonly match: readonly string[];
}
