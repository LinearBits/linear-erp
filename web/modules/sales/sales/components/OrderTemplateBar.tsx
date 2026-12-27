import type { ErpEntityField } from '@erp/kit/entity';
import { DraftTemplateBar, type DraftTemplate } from '@erp/components/templates/DraftTemplateBar';
import { DOC_KINDS, type DocKind, type DocumentDraft } from '../lib/orderComposer';
import { ORDER_TEMPLATES } from '../lib/orderTemplateList';
import {
  describeOrderTemplate,
  kindsFor,
  layOrderTemplate,
  ORDER_TEMPLATE_REFS,
  orderTemplateElsewhere,
  orderTemplateValues,
  takeKeptValues,
  templateKinds,
  type LaidOrderTemplate,
} from '../lib/orderTemplates';

/** Documents to start from, and this one kept to start others from. */
export function OrderTemplateBar({
  kind,
  kinds,
  onKind,
  start,
  draft,
  laid,
  currency,
  allowed,
  onChange,
}: {
  readonly kind: DocKind;
  /** The kinds the role may create; empty for an edit or a copy, which take no template. */
  readonly kinds: readonly DocKind[];
  readonly onKind: (kind: DocKind) => void;
  readonly start: DocumentDraft;
  readonly draft: DocumentDraft;
  readonly laid: LaidOrderTemplate | null;
  /** The company's own. */
  readonly currency: string;
  readonly allowed: (field: ErpEntityField) => boolean;
  readonly onChange: (draft: DocumentDraft, laid: LaidOrderTemplate) => void;
}) {
  const pick = (template: DraftTemplate | null) => {
    const wanted = template ? templateKinds(template.payload) : [];
    const next = wanted.includes(kind) ? kind : (wanted.find((k) => kinds.includes(k)) ?? kind);
    if (next !== kind) onKind(next);
    const result = layOrderTemplate({
      id: template?.id ?? null,
      values: template?.payload ?? null,
      kind: next,
      draft,
      start,
      laid,
      allowed,
    });
    onChange(result.draft, result.laid);
  };
  return (
    <DraftTemplateBar
      surface="order-composer"
      noun={DOC_KINDS[kind].label.toLowerCase()}
      builtIn={ORDER_TEMPLATES}
      usable={(template) => templateKinds(template.payload).some((k) => kinds.includes(k))}
      near={(template) => templateKinds(template.payload).includes(kind)}
      refFields={ORDER_TEMPLATE_REFS}
      elsewhere={orderTemplateElsewhere}
      describe={describeOrderTemplate}
      current={orderTemplateValues(kind, draft, currency, undefined, laid)}
      fixed={{ kinds: kindsFor(kind, draft) }}
      category={{ Quotation: 'Quotations', SalesOrder: 'Orders', Invoice: 'Invoices' }[kind]}
      activeId={laid?.id ?? null}
      kept={laid?.kept.map((field) => field.label) ?? []}
      onPick={pick}
      onReplaceKept={() => laid && onChange(takeKeptValues(draft, laid), { ...laid, kept: [] })}
      pickable={kinds.length > 0}
    />
  );
}
