import { useMemo } from 'react';
import { RecordTemplateDialog } from '@linearbits/shared/templates/ui';
import { useToast } from '@linearbits/sdk/ui';
import { templateLibrary } from '@/lib/templates';
import {
  nounInSentence,
  titleFieldOf,
  type ErpEntitySurface,
  type ErpRecord,
} from '@erp/kit/entity';
import { keepableValues, pickValues, templateKeepables } from '@erp/kit/recordTemplates';
import { savedValues, type RecordValues } from '@erp/kit/savedTemplates';
import { recordTemplateSurface } from '@erp/kit/templateLinks';
import { useErpCompany } from '@erp/hooks/useErpSession';
import { useRefLabels } from '@erp/hooks/useRefLabels';
import type { RecordTemplate } from './useRecordTemplates';

const NO_ROWS: readonly ErpRecord[] = [];

/** Name a template made from `record`, or change one that was saved before. */
export function RecordTemplateSave({
  surface,
  record = null,
  defaults,
  wording,
  editing = null,
  onUpdateServer,
  onClose,
}: {
  readonly surface: ErpEntitySurface;
  /** The values to keep. The dialog is open while this or `editing` is set. */
  readonly record?: ErpRecord | null | undefined;
  /** What the form fills in by itself, so it is not offered. */
  readonly defaults?: RecordValues | undefined;
  /** What the form's template says for the values it still fills in, before their dates were worked out. */
  readonly wording?: RecordValues | undefined;
  readonly editing?: RecordTemplate | null | undefined;
  readonly onUpdateServer?:
    | ((
        template: RecordTemplate,
        title: string,
        payload: Record<string, unknown>,
      ) => Promise<boolean>)
    | undefined;
  readonly onClose: () => void;
}) {
  const toast = useToast();
  const company = useErpCompany();
  const fallbackCurrency = company?.currency;
  const source = (editing?.payload as ErpRecord | undefined) ?? record;
  const refLabels = useRefLabels(surface.fields, source ? [source] : NO_ROWS);
  const noun = nounInSentence(surface.noun);
  const values = useMemo(() => {
    const options = { refLabels, fallbackCurrency };
    if (editing) return templateKeepables(surface, editing.payload, options);
    return record ? keepableValues(surface, record, { ...options, defaults, wording }) : [];
  }, [defaults, editing, fallbackCurrency, record, refLabels, surface, wording]);
  if (!source) return null;
  const titleKey = titleFieldOf(surface);
  // "Rent for December 2026" would name the template after one month.
  const title = editing?.title ?? (wording?.[titleKey] === undefined && record?.[titleKey]);

  return (
    <RecordTemplateDialog
      key={editing?.id ?? 'new'}
      open
      onClose={onClose}
      noun={noun}
      fields={values}
      suggestedTitle={typeof title === 'string' ? title : undefined}
      onSave={({ title: name, keys }) => {
        if (editing?.serverId && onUpdateServer) {
          void onUpdateServer(editing, name, pickValues(values, keys))
            .then((ok) => {
              if (ok) toast.push(`Saved “${name}”`, 'success');
            })
            .catch((err) => {
              toast.push(
                err instanceof Error ? err.message : 'Could not update shared template.',
                'error',
              );
            });
          return;
        }
        const library = templateLibrary('erp', recordTemplateSurface(surface));
        const before = library.getState().items.find((item) => item.id === editing?.id);
        const saved = library.save<RecordValues>({
          ...before,
          title: name,
          payload: savedValues(
            surface,
            pickValues(values, keys),
            company?.id,
            before?.payload as RecordValues | undefined,
          ),
        });
        toast.push(
          editing
            ? `Saved “${saved.title}”`
            : `Saved “${saved.title}”. Pick it when you add a ${noun}.`,
          'success',
        );
      }}
    />
  );
}
