import { useId, useState } from 'react';
import { ArrowLeftIcon } from 'lucide-react';
import { countOf, formatList } from '@erp/kit/format';
import type { TemplateValues } from '@linearbits/shared/templates';
import {
  TemplateFields,
  TemplateGallery,
  TemplateText,
  templateFieldId,
  useTemplateAnswers,
  useTemplateDraft,
  type TemplateAnswers,
  type TextTemplatePayload,
} from '@linearbits/shared/templates/ui';
import { Btn, chromeText, cn, useToast } from '@linearbits/sdk/ui';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { askedVariables } from './askedVariables';
import {
  hasText,
  lengthProblem,
  mergeTemplateText,
  type TextTemplateMode,
  type TextTemplatePart,
} from './textTemplate';
import type { TextTemplate, TextTemplates } from './useTextTemplates';

export const OWN_TEMPLATES_NOTE =
  'Templates you save follow your account. Colleagues do not see them.';

export interface TextTemplateSheetProps {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly templates: TextTemplates;
  readonly parts: readonly TextTemplatePart[];
  readonly title: string;
  readonly subtitle?: string | undefined;
  /** What the open record and the session know. */
  readonly facts?: TemplateValues | undefined;
  /** Where the facts come from, such as "From this ticket". */
  readonly factsLabel?: string | undefined;
  readonly currency?: string | undefined;
  /** What the form holds now. Words that are there are never dropped without asking. */
  readonly current: TextTemplatePayload;
  /** What the form should hold now. Undo calls it again with the old words and no template. */
  readonly onUse: (next: TextTemplatePayload, template?: TextTemplate) => void;
  readonly useLabel?: string | undefined;
  /** Opens at this template instead of the list. */
  readonly first?: TextTemplate | undefined;
  /**
   * For long texts: a `[[blank]]` the template does not describe is not asked
   * here. It stays in the text, to be written in the editor.
   */
  readonly openBlanks?: boolean | undefined;
}

const LOST_ANSWERS = 'The answers you gave here will be lost.';

/** Pick a text, fill in its blanks, read it, and put it in the form. */
export function TextTemplateSheet(props: TextTemplateSheetProps) {
  // Mounted while open, so each opening starts at the list with no old answers.
  return props.open ? <OpenSheet {...props} /> : null;
}

function OpenSheet({
  onClose,
  templates,
  parts,
  title,
  subtitle = OWN_TEMPLATES_NOTE,
  facts,
  factsLabel,
  currency,
  current,
  onUse,
  useLabel = 'Use this text',
  first,
  openBlanks = false,
}: TextTemplateSheetProps) {
  const [picked, setPicked] = useState<TextTemplate | null>(first ?? null);
  // The list as it is now: an edited template shows its new words.
  const template = picked
    ? (templates.view.templates.find((item) => item.id === picked.id) ?? picked)
    : null;
  // Kept here, so going back to the list and picking the same text finds them again.
  const answers = useTemplateAnswers();
  if (template) {
    return (
      <FillSheet
        key={template.id}
        template={template}
        templates={templates}
        answers={answers}
        parts={parts}
        facts={facts}
        factsLabel={factsLabel}
        currency={currency}
        current={current}
        useLabel={useLabel}
        openBlanks={openBlanks}
        onBack={() => setPicked(null)}
        onClose={onClose}
        onUse={onUse}
      />
    );
  }
  return (
    <Sheet
      open
      onClose={onClose}
      title={title}
      subtitle={subtitle}
      dirty={answers.answered}
      discardBody={LOST_ANSWERS}
    >
      <TemplateGallery {...templates.gallery} onPick={setPicked} createLabel="Write your own" />
    </Sheet>
  );
}

function FillSheet({
  template,
  templates,
  answers,
  parts,
  facts,
  factsLabel,
  currency,
  current,
  useLabel,
  openBlanks,
  onBack,
  onClose,
  onUse,
}: Omit<TextTemplateSheetProps, 'open' | 'title' | 'subtitle' | 'useLabel' | 'first'> & {
  readonly template: TextTemplate;
  readonly answers: TemplateAnswers;
  readonly useLabel: string;
  readonly onBack: () => void;
}) {
  const toast = useToast();
  const prefix = useId();
  const [asked, setAsked] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const draft = useTemplateDraft(template, {
    context: facts,
    remembered: templates.view.answers,
    answers,
    currency,
  });
  const typed = hasText(current);
  const changes = (next: TextTemplatePayload) =>
    parts.some(({ key }) => (next[key] ?? '') !== (current[key] ?? ''));
  // A one-line text only goes into an empty field, so adding can come to nothing.
  const addable = typed && changes(mergeTemplateText(parts, current, draft.render(), 'add'));
  const described = new Set((template.variables ?? []).map((variable) => variable.key));
  const variables = askedVariables(template.payload, draft.variables, draft.values).filter(
    ({ key }) => !openBlanks || described.has(key),
  );
  const unfinished = variables.filter(({ key }) => draft.problems[key] !== undefined);
  const blanks = unfinished.length;

  const goTo = (key: string) => {
    const field = document.getElementById(templateFieldId(prefix, key));
    field?.scrollIntoView({ block: 'center' });
    field?.focus();
  };

  const use = (mode: TextTemplateMode) => {
    const first = unfinished[0];
    if (first && !asked) {
      setAsked(true);
      goTo(first.key);
      return;
    }
    const filled = draft.render();
    const next = mergeTemplateText(parts, current, filled, mode);
    const tooLong = lengthProblem(parts, next);
    if (tooLong) {
      setError(tooLong);
      return;
    }
    templates.markUsed(template, draft.values);
    onUse(next, template);
    if (typed && !changes(next)) {
      toast.push('Nothing changed. This text is already there.', 'info');
    } else if (typed) {
      const kept = parts.filter(({ key }) => {
        const text = (filled[key] ?? '').trim();
        return text && next[key] === current[key] && text !== (current[key] ?? '').trim();
      });
      const added = kept.length
        ? `Text added. Kept what you typed in ${formatList(kept.map((part) => part.label))}.`
        : 'Text added';
      toast.push(mode === 'replace' ? 'Text replaced' : added, 'success', {
        label: 'Undo',
        onClick: () => onUse(current),
      });
    }
    onClose();
  };

  return (
    <Sheet
      open
      onClose={onClose}
      dirty={answers.answered}
      discardBody={LOST_ANSWERS}
      title={template.title}
      subtitle={template.when ?? template.description}
      footer={
        <>
          {asked && blanks > 0 && (
            <p role="status" className={cn(chromeText.xs, 'm-0 me-auto text-warn')}>
              {`${countOf(blanks, 'blank')} left. Fill it in, or use the text and finish it there.`}
            </p>
          )}
          <SheetCancel />
          {typed && (
            <Btn variant={addable ? 'ghost' : 'primary'} onClick={() => use('replace')}>
              Replace what is there
            </Btn>
          )}
          {(addable || !typed) && (
            <Btn variant="primary" onClick={() => use(typed ? 'add' : 'replace')}>
              {asked && blanks > 0 ? 'Use it with blanks' : typed ? 'Add below' : useLabel}
            </Btn>
          )}
        </>
      }
    >
      <div className="flex flex-col gap-4">
        <Btn
          size="xs"
          variant="quiet"
          className="self-start"
          icon={<ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:rotate-180" />}
          onClick={onBack}
        >
          All templates
        </Btn>
        {error && <ErpFormError>{error}</ErpFormError>}
        {variables.length > 0 && (
          <TemplateFields
            variables={variables}
            resolved={draft.resolved}
            onChange={(key, value) => {
              setError(null);
              draft.setValue(key, value);
            }}
            onReset={draft.resetValue}
            contextLabel={factsLabel}
            problems={asked ? draft.problems : undefined}
            currency={currency}
            idPrefix={prefix}
          />
        )}
        <section aria-label="Preview" className="flex min-w-0 flex-col gap-2">
          <h3 className={cn(chromeText.sm, 'm-0 font-semibold text-ink')}>Preview</h3>
          <div className="flex flex-col gap-3 rounded-[var(--radius)] border border-edge bg-panel2 p-3">
            {parts
              .filter((part) => (template.payload[part.key] ?? '').trim())
              .map((part) => (
                <div key={part.key} className="min-w-0">
                  {parts.length > 1 && (
                    <p className={cn(chromeText.xs, 'm-0 mb-0.5 text-ink3')}>{part.label}</p>
                  )}
                  <TemplateText
                    formatted={part.formatted}
                    segments={draft.segments(template.payload[part.key] ?? '')}
                    onPickGap={goTo}
                  />
                </div>
              ))}
          </div>
        </section>
      </div>
    </Sheet>
  );
}
