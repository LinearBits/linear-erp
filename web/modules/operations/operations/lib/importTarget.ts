import { customChoiceOf } from '@erp/kit/customFields';
import type { ErpEntityField } from '@erp/kit/entity';

type ImportFieldType = 'text' | 'email' | 'number' | 'integer' | 'date' | 'choice';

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
  /** A `choice` field's value for a cell; undefined for a cell that names none. */
  readonly choiceOf?: ((cell: string) => string | undefined) | undefined;
  readonly choices?: readonly string[] | undefined;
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

/** The target with only the fields this person may set. */
export function targetFor(
  target: ImportTarget,
  can: (permission: string) => boolean,
): ImportTarget {
  const fields = target.fields.filter((f) => !f.permission || can(f.permission));
  return fields.length === target.fields.length ? target : { ...target, fields };
}

/** `target` with a column for each of the company's own fields the viewer may fill in. */
export function withOwnFields(target: ImportTarget, own: readonly ErpEntityField[]): ImportTarget {
  const fields = own
    .filter((field) => !field.readOnly)
    .map((field): ImportField => {
      const base = {
        key: field.key,
        label: field.label,
        ...(field.required ? { required: true } : {}),
        aliases: [field.key.slice(field.key.indexOf('.') + 1)],
      };
      if (field.type === 'enum')
        return {
          ...base,
          type: 'choice',
          choices: (field.options ?? []).map((option) => option.label),
          choiceOf: (cell) => customChoiceOf(field, cell),
        };
      return {
        ...base,
        type: field.type === 'number' || field.type === 'date' ? field.type : 'text',
      };
    });
  return fields.length ? { ...target, fields: [...target.fields, ...fields] } : target;
}
