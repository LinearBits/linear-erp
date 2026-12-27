import { useMemo, useState } from 'react';
import type { ErpEntityField } from '@erp/kit/entity';
import type { FormDraft } from '@erp/kit/formDraft';
import { DraftTemplateBar, type DraftTemplate } from '@erp/components/templates/DraftTemplateBar';
import {
  describePurchaseTemplate,
  layPurchaseTemplate,
  PURCHASE_TEMPLATE_REFS,
  purchaseTemplateElsewhere,
  purchaseTemplateRows,
  purchaseTemplateValues,
  type LaidPurchaseTemplate,
} from '../lib/purchaseTemplates';
import type { DraftLinesState } from './useDraftLines';

/** Orders and requests to start from, and this one kept to start others from. */
export function PurchaseTemplateBar({
  surface,
  noun,
  builtIn,
  fields,
  form,
  draft,
  onForm,
}: {
  readonly surface: string;
  readonly noun: string;
  readonly builtIn: readonly DraftTemplate[];
  readonly fields: readonly ErpEntityField[];
  /** What the page's fields hold, by key. */
  readonly form: FormDraft;
  readonly draft: DraftLinesState;
  readonly onForm: (form: FormDraft) => void;
}) {
  const [laid, setLaid] = useState<LaidPurchaseTemplate | null>(null);
  const describe = useMemo(() => describePurchaseTemplate(fields), [fields]);
  return (
    <DraftTemplateBar
      surface={surface}
      noun={noun}
      builtIn={builtIn}
      refFields={PURCHASE_TEMPLATE_REFS}
      refRows={purchaseTemplateRows}
      describe={describe}
      elsewhere={purchaseTemplateElsewhere}
      current={purchaseTemplateValues(fields, form, draft.lines, undefined, laid)}
      activeId={laid?.id ?? null}
      kept={laid?.kept.map((field) => field.label) ?? []}
      onPick={(template) => {
        const next = layPurchaseTemplate({
          id: template?.id ?? null,
          values: template?.payload ?? null,
          fields,
          form,
          laid,
        });
        setLaid(next.laid);
        onForm(next.form);
        draft.layLines(next.lines);
      }}
      onReplaceKept={() => {
        if (!laid) return;
        onForm({
          ...form,
          ...Object.fromEntries(laid.kept.map(({ key }) => [key, laid.base[key] ?? ''])),
        });
        setLaid({ ...laid, kept: [] });
      }}
    />
  );
}
