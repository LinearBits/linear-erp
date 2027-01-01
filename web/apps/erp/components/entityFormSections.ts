import type { DialogStepTabItem } from '@linearbits/sdk/ui';
import { splitAdvanced } from '@erp/kit/advancedFields';
import type { ErpEntityField, ErpEntitySurface } from '@erp/kit/entity';
import type { FormDraft } from '@erp/kit/formDraft';
import { rowsSpec } from '@erp/kit/rows';

export interface ErpFormSection {
  readonly id: string;
  readonly label: string;
  readonly fields: readonly ErpEntityField[];
}

export interface ErpFormTabsSummary {
  readonly items: readonly DialogStepTabItem<string>[];
  readonly requiredMissing: number;
}

/**
 * Splits a long ERP entity form (>= 6 fields) into logical architectural tabs:
 * Details (required/core), Line items (if any rows field exists), Additional
 * (non-advanced optional fields), and Advanced (rare/accounting/custom fields).
 * Short forms (< 6 fields) stay single-view so quick creates stay one click.
 */
export function buildErpFormSections(
  surface: ErpEntitySurface,
  fields: readonly ErpEntityField[],
): readonly ErpFormSection[] {
  if (fields.length < 6) return [];

  const { shown, advanced } = splitAdvanced(surface.entity, fields);
  const rowFields = shown.filter((field) => Boolean(rowsSpec(field)));
  const nonRows = shown.filter((field) => !rowsSpec(field));
  const coreRequired = nonRows.filter((field) => field.required);
  const optionalShown = nonRows.filter((field) => !field.required);

  const sections: ErpFormSection[] = [];
  if (coreRequired.length > 0) {
    // Avoid creating a 1-field "Additional" tab when there is only 1 optional field.
    const mergeSingleOptional = optionalShown.length === 1;
    sections.push({
      id: 'details',
      label: 'Details',
      fields: mergeSingleOptional ? [...coreRequired, ...optionalShown] : coreRequired,
    });
    if (rowFields.length > 0) {
      sections.push({
        id: 'items',
        label: rowFields.length === 1 ? rowFields[0]!.label : 'Items',
        fields: rowFields,
      });
    }
    if (optionalShown.length >= 2) {
      sections.push({ id: 'additional', label: 'Additional', fields: optionalShown });
    }
  } else if (rowFields.length > 0 && nonRows.length > 0) {
    sections.push({ id: 'details', label: 'Details', fields: nonRows });
    sections.push({
      id: 'items',
      label: rowFields.length === 1 ? rowFields[0]!.label : 'Items',
      fields: rowFields,
    });
  } else if (nonRows.length > 0) {
    if (advanced.length > 0) {
      sections.push({ id: 'details', label: 'Details', fields: nonRows });
    } else {
      const splitAt = Math.ceil(nonRows.length / 2);
      sections.push({ id: 'details', label: 'Details', fields: nonRows.slice(0, splitAt) });
      sections.push({ id: 'additional', label: 'Additional', fields: nonRows.slice(splitAt) });
    }
  }

  if (advanced.length > 0) {
    sections.push({ id: 'advanced', label: 'Advanced', fields: advanced });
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
