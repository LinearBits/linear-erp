import type { DialogStepTabItem, SheetSize } from '@linearbits/sdk/ui';
import { splitAdvanced } from '@erp/kit/advancedFields';
import type { ErpEntityField, ErpEntitySurface } from '@erp/kit/entity';
import { ENTITY_FORM_LAYOUTS } from '@erp/kit/entityFormGroups';
import type { FormDraft } from '@erp/kit/formDraft';
import { rowsSpec } from '@erp/kit/rows';

export interface ErpFormSection {
  readonly id: string;
  readonly label: string;
  readonly columns?: 1 | 2 | undefined;
  readonly fields: readonly ErpEntityField[];
}

export interface ErpFormTabsSummary {
  readonly items: readonly DialogStepTabItem<string>[];
  readonly requiredMissing: number;
}

/** Recommended Sheet width preset for an ERP entity create/edit form. */
export function erpEntitySheetSize(
  surface: ErpEntitySurface,
  fields: readonly ErpEntityField[],
): SheetSize {
  const layout = ENTITY_FORM_LAYOUTS[surface.entity];
  if (layout) return layout.size;
  if (fields.length >= 10) return 'lg';
  return 'md';
}

/**
 * Splits a long ERP entity form into logical architectural tabs:
 * uses explicit domain layouts from `ENTITY_FORM_LAYOUTS` when registered
 * (appending any custom/unlisted fields cleanly so nothing is ever lost),
 * and falls back to Details / Items / Additional / Advanced for forms >= 6 fields.
 */
export function buildErpFormSections(
  surface: ErpEntitySurface,
  fields: readonly ErpEntityField[],
): readonly ErpFormSection[] {
  const explicit = ENTITY_FORM_LAYOUTS[surface.entity];
  if (explicit) {
    const byKey = new Map(fields.map((field) => [field.key, field]));
    const assigned = new Set<string>();
    const sections: ErpFormSection[] = [];

    for (const tab of explicit.tabs) {
      const tabFields: ErpEntityField[] = [];
      for (const key of tab.fields) {
        const field = byKey.get(key);
        if (field && !assigned.has(key)) {
          assigned.add(key);
          tabFields.push(field);
        }
      }
      if (tabFields.length > 0) {
        sections.push({
          id: tab.id,
          label: tab.label,
          columns: tab.columns,
          fields: tabFields,
        });
      }
    }

    const leftovers = fields.filter((field) => !assigned.has(field.key));
    if (leftovers.length > 0) {
      if (leftovers.length >= 2 || sections.length === 0) {
        sections.push({
          id: 'more',
          label: 'More',
          columns: explicit.size === 'md' ? 1 : 2,
          fields: leftovers,
        });
      } else {
        const last = sections[sections.length - 1]!;
        sections[sections.length - 1] = {
          ...last,
          fields: [...last.fields, ...leftovers],
        };
      }
    }

    if (sections.length >= 2) return sections;
  }

  if (fields.length < 6) return [];

  const { shown, advanced } = splitAdvanced(surface.entity, fields);
  const rowFields = shown.filter((field) => Boolean(rowsSpec(field)));
  const nonRows = shown.filter((field) => !rowsSpec(field));
  const coreRequired = nonRows.filter((field) => field.required);
  const optionalShown = nonRows.filter((field) => !field.required);
  const cols: 1 | 2 = fields.length >= 10 ? 2 : 1;

  const sections: ErpFormSection[] = [];
  if (coreRequired.length > 0) {
    // Avoid creating a 1-field "Additional" tab when there is only 1 optional field.
    const mergeSingleOptional = optionalShown.length === 1;
    sections.push({
      id: 'details',
      label: 'Details',
      columns: cols,
      fields: mergeSingleOptional ? [...coreRequired, ...optionalShown] : coreRequired,
    });
    if (rowFields.length > 0) {
      sections.push({
        id: 'items',
        label: rowFields.length === 1 ? rowFields[0]!.label : 'Items',
        columns: 1,
        fields: rowFields,
      });
    }
    if (optionalShown.length >= 2) {
      sections.push({
        id: 'additional',
        label: 'Additional',
        columns: cols,
        fields: optionalShown,
      });
    }
  } else if (rowFields.length > 0 && nonRows.length > 0) {
    sections.push({ id: 'details', label: 'Details', columns: cols, fields: nonRows });
    sections.push({
      id: 'items',
      label: rowFields.length === 1 ? rowFields[0]!.label : 'Items',
      columns: 1,
      fields: rowFields,
    });
  } else if (nonRows.length > 0) {
    if (advanced.length > 0) {
      sections.push({ id: 'details', label: 'Details', columns: cols, fields: nonRows });
    } else {
      const splitAt = Math.ceil(nonRows.length / 2);
      sections.push({
        id: 'details',
        label: 'Details',
        columns: cols,
        fields: nonRows.slice(0, splitAt),
      });
      sections.push({
        id: 'additional',
        label: 'Additional',
        columns: cols,
        fields: nonRows.slice(splitAt),
      });
    }
  }

  if (advanced.length > 0) {
    sections.push({ id: 'advanced', label: 'Advanced', columns: cols, fields: advanced });
  }

  return sections.length >= 2 ? sections : [];
}

function isFieldFilled(field: ErpEntityField, draft: FormDraft): boolean {
  const raw = draft[field.key];
  if (field.type === 'boolean') return raw === true;
  const text = typeof raw === 'string' ? raw.trim() : raw ? '1' : '';
  if (!text) return false;
  if (rowsSpec(field) && text === '[]') return false;
  return true;
}

export function summarizeErpFormSections(
  sections: readonly ErpFormSection[],
  draft: FormDraft,
  errorKey: string | null,
): ErpFormTabsSummary {
  let requiredMissing = 0;

  const items: DialogStepTabItem<string>[] = sections.map((section) => {
    const hasError = Boolean(errorKey && section.fields.some((f) => f.key === errorKey));
    const required = section.fields.filter((f) => f.required && f.type !== 'boolean');
    const reqDone = required.filter((f) => isFieldFilled(f, draft)).length;
    const missing = required.length - reqDone;
    requiredMissing += missing;

    const filledCount = section.fields.filter((f) => isFieldFilled(f, draft)).length;

    const status = hasError
      ? ('error' as const)
      : required.length > 0
        ? missing === 0
          ? ('complete' as const)
          : ('pending' as const)
        : filledCount > 0
          ? ('complete' as const)
          : ('optional' as const);

    const description = hasError
      ? '1 error'
      : required.length > 0
        ? missing === 0
          ? `${required.length} required ready`
          : `${missing} required`
        : filledCount > 0
          ? `${filledCount} of ${section.fields.length} set`
          : `${section.fields.length} optional`;

    return {
      id: section.id,
      label: section.label,
      description,
      status,
    };
  });

  return { items, requiredMissing };
}
