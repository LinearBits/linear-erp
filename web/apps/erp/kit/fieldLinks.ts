import type { ErpEntityField, ErpRecord } from './entity';

/** Where a field's value leads in a record's detail: an in-app path and the link's text. */
export interface FieldLink {
  readonly to: string;
  readonly label: string;
}

type LinkOf = (record: ErpRecord) => FieldLink | null;

const FIELD_LINK = Symbol('erp.fieldLink');

type LinkedField = ErpEntityField & { [FIELD_LINK]?: LinkOf };

/**
 * Shows `field` in a record's detail as a link wherever `link` gives one (the
 * record an approval request is about), and as its plain value otherwise.
 */
export function withFieldLink<F extends ErpEntityField>(field: F, link: LinkOf): F {
  Object.defineProperty(field, FIELD_LINK, {
    value: link,
    configurable: true,
    enumerable: false,
    writable: true,
  });
  return field;
}

/** The link `field` shows for `record`, if one was declared and it leads somewhere. */
export function fieldLinkOf(field: ErpEntityField, record: ErpRecord): FieldLink | null {
  return (field as LinkedField)[FIELD_LINK]?.(record) ?? null;
}
