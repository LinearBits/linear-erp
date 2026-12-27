import { chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { TextTemplateBar } from '@erp/components/templates/TextTemplateBar';
import { useTemplateFacts } from '@erp/components/templates/useTemplateFacts';
import {
  PO_NOTE_CATEGORIES,
  PO_NOTE_LIBRARY,
  PO_NOTE_PARTS,
  PO_NOTE_VARIABLES,
} from '../lib/poNotes';
import { PO_NOTE_TEMPLATES } from '../lib/poPresets';

/** The notes line without `text`, for a second press on a note that is already there. */
function withoutLine(notes: string, text: string): string {
  return notes
    .split('\n')
    .filter((line) => line.trim() !== text)
    .join('\n')
    .trim();
}

/** Ready sentences for a purchase order's notes, and longer ones with blanks to fill. */
export function PurchaseNoteTemplates({
  value,
  onChange,
}: {
  readonly value: string;
  readonly onChange: (next: string) => void;
}) {
  const { facts, currency } = useTemplateFacts();
  const lines = value.split('\n').map((line) => line.trim());
  return (
    <div className="flex flex-col gap-1.5">
      <div role="group" aria-label="Note templates" className="flex flex-wrap items-center gap-1">
        {PO_NOTE_TEMPLATES.map((template) => {
          const active = lines.includes(template.text);
          return (
            <button
              tabIndex={0}
              key={template.id}
              type="button"
              aria-pressed={active}
              title={template.text}
              onClick={() =>
                onChange(
                  active
                    ? withoutLine(value, template.text)
                    : value.trim()
                      ? `${value.trim()}\n${template.text}`
                      : template.text,
                )
              }
              className={cn(
                chromeText.xs,
                RADIUS_CTRL,
                focusRing,
                'border px-2 py-0.5 font-medium transition-colors pointer-coarse:min-h-11',
                active
                  ? 'border-[var(--eh-line)] bg-[var(--eh-soft)] text-[var(--eh-ink)]'
                  : 'border-edge bg-panel2 text-ink2 hover:border-edge2 hover:text-ink',
              )}
            >
              {template.label}
            </button>
          );
        })}
      </div>
      <TextTemplateBar
        surface="purchase-note"
        label="More notes"
        builtIn={PO_NOTE_LIBRARY}
        parts={PO_NOTE_PARTS}
        categories={PO_NOTE_CATEGORIES}
        variables={PO_NOTE_VARIABLES}
        facts={facts}
        factsLabel="From your company"
        currency={currency}
        current={{ text: value }}
        useLabel="Add this note"
        onUse={(next) => onChange(next['text'] ?? '')}
      />
    </div>
  );
}
