type ImportFieldType = 'text' | 'email' | 'number' | 'integer' | 'date';

export interface ImportField {
  readonly key: string;
  readonly label: string;
  readonly type: ImportFieldType;
  readonly required?: boolean | undefined;
  /** Other header names that mean this field (lowercase, words). */
  readonly aliases?: readonly string[] | undefined;
  readonly example?: string | undefined;
  /** The permission it takes to set the field; without it the wizard leaves the field out. */
  readonly permission?: string | undefined;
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
}

/** The target with only the fields this person may set. */
export function targetFor(
  target: ImportTarget,
  can: (permission: string) => boolean,
): ImportTarget {
  const fields = target.fields.filter((f) => !f.permission || can(f.permission));
  return fields.length === target.fields.length ? target : { ...target, fields };
}
