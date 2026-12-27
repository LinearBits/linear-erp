import { useState, type ReactNode } from 'react';
import { BookmarkPlusIcon, LayoutTemplateIcon } from 'lucide-react';
import type { TemplateValues } from '@linearbits/shared/templates';
import type { TextTemplatePayload } from '@linearbits/shared/templates/ui';
import { Btn, cn } from '@linearbits/sdk/ui';
import { hasText, type TextTemplatePart } from './textTemplate';
import { TextTemplateSheet, type TextTemplateSheetProps } from './TextTemplateSheet';
import {
  useTextTemplates,
  type TextTemplate,
  type TextTemplates,
  type TextTemplatesOptions,
} from './useTextTemplates';

export interface TextTemplateBarProps extends Omit<TextTemplatesOptions, 'known' | 'parts'> {
  readonly parts: readonly TextTemplatePart[];
  /** The sheet's title and the button's name, such as "Saved replies". */
  readonly label: string;
  readonly facts?: TemplateValues | undefined;
  readonly factsLabel?: string | undefined;
  readonly currency?: string | undefined;
  readonly current: TextTemplatePayload;
  readonly onUse: TextTemplateSheetProps['onUse'];
  readonly useLabel?: string | undefined;
  /** The group a text saved from here starts in. */
  readonly saveCategory?: string | undefined;
  /** While the form is empty, offer this many templates as buttons: starred, then recent, then the first ones. */
  readonly quick?: number | undefined;
  readonly openBlanks?: boolean | undefined;
  readonly disabled?: boolean | undefined;
  readonly className?: string | undefined;
}

/**
 * React sends events up its own tree, through portals: without this, saving a
 * template from a dialog would also submit the form the buttons sit in.
 */
function DetachedForms({ children }: { readonly children: ReactNode }) {
  return (
    <div className="contents" onSubmit={(event) => event.stopPropagation()}>
      {children}
    </div>
  );
}

function quickTemplates(view: TextTemplates['view'], count: number): readonly TextTemplate[] {
  if (count === 0) return [];
  const byId = new Map(view.templates.map((template) => [template.id, template]));
  const ids = [...view.stars, ...view.recent, ...view.templates.map((template) => template.id)];
  return [...new Set(ids)].flatMap((id) => byId.get(id) ?? []).slice(0, count);
}

/** The two buttons beside a text box: start from a template, and keep this text as one. */
export function TextTemplateBar({
  parts,
  label,
  facts,
  factsLabel,
  currency,
  current,
  onUse,
  useLabel,
  saveCategory,
  quick = 0,
  openBlanks,
  disabled = false,
  className,
  ...options
}: TextTemplateBarProps) {
  const [open, setOpen] = useState<TextTemplate | true | null>(null);
  const templates = useTextTemplates({ ...options, parts, known: facts });
  const empty = !hasText(current);
  return (
    <div data-print="hide" className={cn('flex flex-wrap items-center gap-1.5', className)}>
      <Btn
        size="xs"
        variant="ghost"
        aria-haspopup="dialog"
        disabled={disabled}
        icon={<LayoutTemplateIcon aria-hidden="true" className="size-3.5" />}
        onClick={() => setOpen(true)}
      >
        {label}
      </Btn>
      {empty &&
        quickTemplates(templates.view, quick).map((template) => (
          <Btn
            key={template.id}
            size="xs"
            variant="quiet"
            aria-haspopup="dialog"
            disabled={disabled}
            title={template.when ?? template.description}
            onClick={() => setOpen(template)}
          >
            {template.title}
          </Btn>
        ))}
      {!empty && (
        <Btn
          size="xs"
          variant="quiet"
          aria-haspopup="dialog"
          disabled={disabled}
          icon={<BookmarkPlusIcon aria-hidden="true" className="size-3.5" />}
          onClick={() =>
            templates.saveAs(current, saveCategory ? { category: saveCategory } : undefined)
          }
        >
          Save as template
        </Btn>
      )}
      <DetachedForms>
        <TextTemplateSheet
          open={open !== null}
          onClose={() => setOpen(null)}
          first={open === true || open === null ? undefined : open}
          openBlanks={openBlanks}
          templates={templates}
          parts={parts}
          title={label}
          facts={facts}
          factsLabel={factsLabel}
          currency={currency}
          current={current}
          onUse={onUse}
          useLabel={useLabel}
        />
        {templates.editor}
      </DetachedForms>
    </div>
  );
}
