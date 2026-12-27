import { CheckIcon, PlusIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';
import { TextTemplateBar } from '@erp/components/templates/TextTemplateBar';
import { useTemplateFacts } from '@erp/components/templates/useTemplateFacts';
import { TERM_CATEGORIES, TERM_PARTS, TERM_TEMPLATES, TERM_VARIABLES } from '../lib/documentTerms';

export interface DocumentTextTemplate {
  readonly id: string;
  readonly label: string;
  readonly text: string;
}

/** The terms that need no answer: one press adds the clause, once. */
export const SALES_DOCUMENT_TEMPLATES: readonly DocumentTextTemplate[] = [
  {
    id: 'validity',
    label: 'Validity',
    text: 'Prices are valid until the date shown on this document and may change after it.',
  },
  {
    id: 'advance',
    label: '50% advance',
    text: 'Payment: 50% on order confirmation, the balance on delivery.',
  },
  {
    id: 'net30',
    label: 'Net 30',
    text: 'Payment is due within 30 calendar days from the invoice date.',
  },
  {
    id: 'delivery',
    label: '7-day delivery',
    text: 'Delivery within 7 working days of order confirmation, subject to stock.',
  },
  {
    id: 'vat',
    label: 'VAT included',
    text: 'Prices include applicable VAT unless stated otherwise.',
  },
  {
    id: 'returns',
    label: '14-day returns',
    text: 'Unused items may be returned in original packaging within 14 days with proof of purchase.',
  },
];

export function appendTemplateText(current: string, snippet: string): string {
  const trimmed = current.trim();
  if (!trimmed) return snippet;
  if (trimmed.includes(snippet)) return current;
  return `${trimmed}\n${snippet}`;
}

export function removeTemplateText(current: string, snippet: string): string {
  const lines = current.split('\n');
  const kept = lines.filter((line) => line.trim() !== snippet);
  return (kept.length < lines.length ? kept.join('\n') : current.replace(snippet, '')).trim();
}

export function DocumentTextTemplates({
  value,
  onChange,
  templates = SALES_DOCUMENT_TEMPLATES,
}: {
  readonly value: string;
  readonly onChange: (next: string) => void;
  readonly templates?: readonly DocumentTextTemplate[] | undefined;
}) {
  const { facts, currency } = useTemplateFacts();
  return (
    <div className="flex flex-col gap-1.5" role="group" aria-label="Insert standard terms">
      <span className={cn(chromeText.xs, 'text-ink3')}>Quick terms</span>
      <div className="flex flex-wrap gap-1">
        {templates.map((tpl) => {
          const applied = value.includes(tpl.text);
          return (
            <button
              tabIndex={0}
              key={tpl.id}
              type="button"
              aria-pressed={applied}
              title={tpl.text}
              onClick={() =>
                onChange(
                  applied
                    ? removeTemplateText(value, tpl.text)
                    : appendTemplateText(value, tpl.text),
                )
              }
              className={cn(
                chromeText.xs,
                focusRing,
                'inline-flex items-center gap-1 rounded-full border px-2 py-0.5 font-medium transition-colors',
                applied
                  ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                  : 'border-edge bg-panel2/60 text-ink2 hover:border-[var(--eh-line)] hover:text-ink',
              )}
            >
              {applied ? (
                <CheckIcon aria-hidden="true" className="size-3 shrink-0" />
              ) : (
                <PlusIcon aria-hidden="true" className="size-3 shrink-0" />
              )}
              <span>{tpl.label}</span>
            </button>
          );
        })}
      </div>
      <TextTemplateBar
        surface="sales-terms"
        label="More terms"
        builtIn={TERM_TEMPLATES}
        parts={TERM_PARTS}
        categories={TERM_CATEGORIES}
        variables={TERM_VARIABLES}
        facts={facts}
        factsLabel="From your company"
        currency={currency}
        current={{ text: value }}
        useLabel="Add these terms"
        onUse={(next) => onChange(next['text'] ?? '')}
      />
    </div>
  );
}
