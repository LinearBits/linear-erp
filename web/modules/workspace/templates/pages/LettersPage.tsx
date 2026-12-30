import { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { ScrollTextIcon } from 'lucide-react';
import { TemplateGallery, type TextTemplatePayload } from '@linearbits/shared/templates/ui';
import { useTemplateLibrary } from '@/lib/templates';
import { useErpCan } from '@erp/hooks/useErpSession';
import { ErpPage } from '@erp/components/ErpPage';
import { ErpSection } from '@erp/components/PageKit';
import { useTextTemplates, type TextTemplate } from '@erp/components/templates/useTextTemplates';
import { useLetterFacts } from '../hooks/useLetterFacts';
import { READERS, usualReader, type LetterReader } from '../lib/letterFacts';
import { LETTERS, needsPay } from '../lib/letters';
import { LETTER_CATEGORIES, LETTER_PARTS, LETTER_VARIABLES } from '../lib/letters/letterParts';
import { LetterWriter } from '../components/LetterWriter';

const WITHOUT_PAY = LETTERS.filter((letter) => !needsPay(letter));

/**
 * `/erp/templates/letters`: `?letter=` opens one, and `?employee=`,
 * `?customer=` or `?supplier=` fills it from that record.
 */
export default function LettersPage() {
  const can = useErpCan();
  const canSeePay = can('employeecompensation:view');
  const [params, setParams] = useSearchParams();
  const [chosen, setChosen] = useState<LetterReader | null>(null);
  const letterId = params.get('letter') ?? '';
  const builtIn = canSeePay ? LETTERS : WITHOUT_PAY;

  const named = READERS.find((item) => item.entity && params.get(item.value))?.value;
  const wanted = named ?? chosen ?? null;
  const allowed = (reader: LetterReader) => {
    const permission = READERS.find((item) => item.value === reader)?.permission;
    return !permission || can(permission);
  };
  const library = useTemplateLibrary<TextTemplatePayload>('erp', 'letter', builtIn);
  const shown = useMemo(
    () => (canSeePay ? library.templates : library.templates.filter((item) => !needsPay(item))),
    [canSeePay, library.templates],
  );
  const template = letterId ? shown.find((item) => item.id === letterId) : undefined;
  const usual = usualReader(template?.category, letterId);
  const reader = allowed(wanted ?? usual) ? (wanted ?? usual) : 'other';
  const readerId = reader === 'other' ? '' : (params.get(reader) ?? '');

  const facts = useLetterFacts(reader, readerId);
  const templates = useTextTemplates({
    surface: 'letter',
    builtIn,
    parts: LETTER_PARTS,
    categories: LETTER_CATEGORIES,
    variables: LETTER_VARIABLES,
    known: facts.facts,
  });

  const show = (next: Readonly<Record<string, string>>, replace = false) =>
    setParams(new URLSearchParams(next), { replace });
  const open = (item: TextTemplate) => {
    const usualOf = usualReader(item.category, item.id);
    const keep = named && (named === usualOf || usualOf === 'other') ? named : null;
    setChosen(null);
    show({ letter: item.id, ...(keep ? { [keep]: params.get(keep) ?? '' } : {}) });
  };

  return (
    <ErpPage
      size={template ? 'large' : 'default'}
      icon={ScrollTextIcon}
      eyebrow="Templates"
      title="Letters"
      description="Certificates, offers, warnings, payment letters and more, on your letterhead."
    >
      {template ? (
        <LetterWriter
          key={`${template.id}:${canSeePay}`}
          template={template}
          templates={templates}
          reader={reader}
          readerId={readerId}
          facts={facts}
          onReader={(next, id) => {
            setChosen(next);
            // Going back to the person before would put this one's answers under their name.
            show({ letter: template.id, ...(id ? { [next]: id } : {}) }, true);
          }}
          onBack={() => show(named ? { [named]: params.get(named) ?? '' } : {})}
        />
      ) : (
        <ErpSection
          title="Pick a letter"
          description="Fill it in, then print it, save it as a PDF or copy the text. Letters are not kept here. Templates you save follow your account; colleagues do not see them."
          collapsible={false}
          padded
        >
          <TemplateGallery
            {...templates.gallery}
            templates={shown}
            onPick={open}
            createLabel="Write your own"
          />
        </ErpSection>
      )}
      {templates.editor}
    </ErpPage>
  );
}
