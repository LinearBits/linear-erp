import { useEffect, useId, useRef, useState } from 'react';
import {
  ArrowLeftIcon,
  CopyIcon,
  DownloadIcon,
  PencilLineIcon,
  PrinterIcon,
  SaveIcon,
} from 'lucide-react';
import { saveBlob } from '@erp-platform/api/attachments';
import { renderTemplate, resolveDynamicValue } from '@linearbits/shared/templates';
import { TemplateFields, templateFieldId, useTemplateDraft } from '@linearbits/shared/templates/ui';
import { Btn, chromeText, cn, Field, TextArea, TextInput, useToast } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import { useErpCan } from '@erp/hooks/useErpSession';
import { useScreenPref } from '@erp/hooks/useScreenPref';
import { ErpColumns, ErpSection, ErpStack, ErpSwitch } from '@erp/components/PageKit';
import { printElement } from '@erp/components/printFrame';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';
import { askedVariables } from '@erp/components/templates/askedVariables';
import { unfilledBlanks } from '@erp/components/templates/textTemplate';
import type { TextTemplate, TextTemplates } from '@erp/components/templates/useTextTemplates';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import type { useLetterFacts } from '../hooks/useLetterFacts';
import { READERS, type LetterReader } from '../lib/letterFacts';
import { letterAsText, letterDirection } from '../lib/letterText';
import { isPayField, letterCaution } from '../lib/letters';
import { LETTER_PARTS, type LetterPayload } from '../lib/letters/letterParts';
import { LetterPaper } from './LetterPaper';

/** One letter: who it is for, its blanks, the paper, and the ways out. */
export function LetterWriter({
  template,
  templates,
  reader,
  readerId,
  facts: { facts, currency, head, known, loading, error, canSeePay },
  onReader,
  onBack,
}: {
  readonly template: TextTemplate;
  readonly templates: TextTemplates;
  readonly reader: LetterReader;
  readonly readerId: string;
  readonly facts: ReturnType<typeof useLetterFacts>;
  readonly onReader: (reader: LetterReader, id: string) => void;
  readonly onBack: () => void;
}) {
  const can = useErpCan();
  const toast = useToast();
  const prefix = useId();
  const paper = useRef<HTMLDivElement>(null);
  const [showHead, setShowHead] = useScreenPref<boolean>('letterhead', true);
  const [day, setDay] = useState(() => resolveDynamicValue('@today'));
  const [reference, setReference] = useState('');
  const [words, setWords] = useState<LetterPayload | null>(null);
  const [changed, setChanged] = useState(false);
  const [asked, setAsked] = useState(false);
  const draft = useTemplateDraft(template, {
    context: facts,
    remembered: templates.view.answers,
    currency,
  });
  const { guard, prompt } = useUnsavedChanges(changed, {
    title: 'Leave this letter?',
    body: 'You have not printed or copied it. Letters are not kept here.',
    confirmLabel: 'Leave it',
  });

  const { resetValue } = draft;
  const answered = readerId ? known.join(' ') : '';
  // A name typed before a person was picked would hide the one on the record.
  useEffect(() => {
    for (const key of answered.split(' ')) if (key) resetValue(key);
  }, [answered, readerId, resetValue]);

  const written = { to: '', signature: '', acceptance: '', ...draft.render() } as LetterPayload;
  const letter = words ?? written;
  const variables = askedVariables(template.payload, draft.variables, draft.values).filter(
    ({ key }) => canSeePay || !isPayField(key),
  );
  const blanks = unfilledBlanks(...Object.values(letter));
  const wrong = words ? [] : variables.filter(({ key }) => draft.problems[key] !== undefined);
  const firstMissing = wrong[0]?.key ?? variables.find(({ label }) => blanks.includes(label))?.key;
  const dayFormat = letterDirection(letter) === 'rtl' ? 'iso' : 'full';
  const date = day ? renderTemplate(`{{day | date:"${dayFormat}"}}`, { day }) : '';
  const caution = letterCaution(template);
  const readers = READERS.filter((item) => !item.permission || can(item.permission));
  const entity = READERS.find((item) => item.value === reader)?.entity ?? '';
  const readerLabel = READERS.find((item) => item.value === reader)?.label ?? '';

  const goTo = (key: string | undefined) => {
    const field = key ? document.getElementById(templateFieldId(prefix, key)) : null;
    field?.scrollIntoView?.({ block: 'center' });
    field?.focus();
  };
  const change = () => {
    setChanged(true);
    setAsked(false);
  };
  const forReader = (next: LetterReader, id: string) => {
    const go = () => {
      // Another person's answers never stay in the letter.
      if (readerId) {
        draft.resetAll();
        setReference('');
        setDay(resolveDynamicValue('@today'));
      }
      setWords(null);
      if (readerId || words) setChanged(false);
      setAsked(false);
      onReader(next, id);
    };
    if (readerId || words) guard(go);
    else go();
  };
  /** False the first time a letter has blanks: they are shown, and a second press goes on. */
  const ready = () => {
    if (loading) return false;
    if (wrong.length === 0 && (blanks.length === 0 || asked)) return true;
    setAsked(true);
    goTo(firstMissing);
    return false;
  };
  const reset = () =>
    guard(() => {
      draft.resetAll();
      setWords(null);
      setDay(resolveDynamicValue('@today'));
      setReference('');
      setChanged(false);
      setAsked(false);
    });
  const done = () => {
    setChanged(false);
    templates.markUsed(template, draft.values);
  };
  const print = () => {
    if (!paper.current || !ready()) return;
    const title = [template.title, facts[reader]].filter(Boolean).join(' - ');
    if (printElement(paper.current, title)) done();
    else toast.push('Could not open the print window. Copy the text instead.', 'error');
  };
  const copy = async () => {
    if (!ready()) return;
    try {
      await navigator.clipboard.writeText(letterAsText(letter, date, reference.trim()));
      toast.push('Letter copied', 'success');
      done();
    } catch {
      toast.push('Could not copy. Select the letter and copy it instead.', 'error');
    }
  };
  const download = () => {
    if (!ready()) return;
    const text = letterAsText(letter, date, reference.trim());
    const filename = template.title.replace(/[\\/:*?"<>|\u0000-\u001f]/g, '-').trim() || 'Letter';
    saveBlob(new Blob([text], { type: 'text/plain;charset=utf-8' }), `${filename}.txt`);
    done();
  };

  return (
    <ErpStack>
      <div className="flex flex-wrap items-center gap-2">
        <Btn
          variant="quiet"
          icon={<ArrowLeftIcon aria-hidden="true" className="size-3.5 rtl:rotate-180" />}
          onClick={() => guard(onBack)}
        >
          All letters
        </Btn>
        <h2
          className={cn(
            chromeText.base,
            'm-0 min-w-0 flex-1 basis-full font-semibold text-ink sm:basis-0',
          )}
        >
          {template.title}
        </h2>
        <Btn variant="quiet" onClick={reset}>
          Reset letter
        </Btn>
        <Btn
          variant="quiet"
          icon={<SaveIcon aria-hidden="true" className="size-3.5" />}
          disabled={loading}
          onClick={() =>
            templates.saveAs(words ?? template.payload, {
              title: `${template.title} (my wording)`,
              category: template.category,
              basedOn: template.id,
              ...(words ? {} : { variables: template.variables }),
            })
          }
        >
          Save as template
        </Btn>
        <Btn
          variant="ghost"
          icon={<CopyIcon aria-hidden="true" className="size-3.5" />}
          disabled={loading}
          onClick={() => void copy()}
        >
          Copy text
        </Btn>
        <Btn
          variant="ghost"
          disabled={loading}
          icon={<DownloadIcon aria-hidden="true" className="size-3.5" />}
          onClick={download}
        >
          Download text
        </Btn>
        <Btn
          variant="primary"
          icon={<PrinterIcon aria-hidden="true" className="size-3.5" />}
          disabled={loading}
          onClick={print}
        >
          {asked && blanks.length > 0 ? 'Print with empty lines' : 'Print or save as PDF'}
        </Btn>
      </div>
      {!words && (blanks.length > 0 || wrong.length > 0) && (
        <div className={cn(chromeText.sm, 'flex flex-wrap items-center gap-2 text-ink3')}>
          {blanks.length > 0 && <span>{countOf(blanks.length, 'blank')} remaining</span>}
          {firstMissing && (
            <Btn
              variant="quiet"
              size="xs"
              onClick={() => {
                setAsked(true);
                goTo(firstMissing);
              }}
            >
              Review missing fields
            </Btn>
          )}
        </div>
      )}
      {asked && blanks.length > 0 && (
        <p role="status" className={cn(chromeText.sm, 'm-0 text-warn')}>
          {`${countOf(blanks.length, 'blank')} left: ${blanks.join(', ')}. Fill them in, or print them as empty lines to write by hand.`}
        </p>
      )}
      {caution && (
        <p
          role="note"
          className={cn(
            chromeText.sm,
            'm-0 rounded-[var(--radius)] border border-edge bg-panel2 px-3 py-2 text-ink2',
          )}
        >
          {caution}
        </p>
      )}
      <ErpColumns from="lg" align="start" template="minmax(0, 1fr) minmax(0, 1.35fr)">
        <ErpStack>
          <ErpSection title="Who is it about?" collapsible={false} padded>
            <div className="flex flex-col gap-3">
              {readers.length > 1 && (
                <Segments
                  label="Fill in from"
                  options={readers}
                  value={reader}
                  onChange={(next) => forReader(next, '')}
                />
              )}
              {entity && (
                <Field label={readerLabel}>
                  <RefPicker
                    entity={entity}
                    name="reader"
                    label={readerLabel}
                    value={readerId}
                    allowCreate={false}
                    placeholder="Type a name"
                    onChange={(id) => forReader(reader, id)}
                  />
                </Field>
              )}
              <p
                role="status"
                className={cn(chromeText.xs, 'm-0', error ? 'text-bad' : 'text-ink3')}
              >
                {error
                  ? 'Could not read this record. You can fill in the fields yourself.'
                  : loading
                    ? 'Reading the record…'
                    : entity
                      ? 'What the record knows is filled in below. You can change it here; the record stays the same.'
                      : 'Type the details below.'}
              </p>
            </div>
          </ErpSection>
          <ErpSection
            title={words ? 'The words' : 'Fill in'}
            collapsible={false}
            padded
            actions={
              <Btn
                size="xs"
                variant="quiet"
                icon={<PencilLineIcon aria-hidden="true" className="size-3.5" />}
                onClick={() => {
                  if (!words) setWords(written);
                  else if (JSON.stringify(words) === JSON.stringify(written)) setWords(null);
                  else guard(() => setWords(null));
                }}
              >
                {words ? 'Back to the fields' : 'Edit the words'}
              </Btn>
            }
          >
            {words ? (
              <div className="flex flex-col gap-3">
                {LETTER_PARTS.map((part) => {
                  const text = words[part.key];
                  const write = (next: string) => {
                    setWords({ ...words, [part.key]: next });
                    change();
                  };
                  return (
                    <Field key={part.key} label={part.label}>
                      {'multiline' in part ? (
                        <TextArea
                          rows={part.key === 'body' ? 18 : 3}
                          dir="auto"
                          value={text}
                          onChange={(event) => write(event.target.value)}
                        />
                      ) : (
                        <TextInput
                          dir="auto"
                          value={text}
                          onChange={(event) => write(event.target.value)}
                        />
                      )}
                    </Field>
                  );
                })}
              </div>
            ) : variables.length > 0 ? (
              <TemplateFields
                variables={variables}
                resolved={draft.resolved}
                onChange={(key, value) => {
                  draft.setValue(key, value);
                  change();
                }}
                onReset={(key) => {
                  draft.resetValue(key);
                  change();
                }}
                contextLabel={
                  readerId ? `From the ${readerLabel.toLowerCase()} record` : 'From your company'
                }
                problems={asked ? draft.problems : undefined}
                currency={currency}
                idPrefix={prefix}
              />
            ) : (
              <p className={cn(chromeText.sm, 'm-0 text-ink3')}>This letter asks for nothing.</p>
            )}
          </ErpSection>
          <ErpSection title="Paper" collapsible={false} padded>
            <div className="flex flex-col gap-3">
              <div className="grid gap-3 sm:grid-cols-2">
                <Field label="Date">
                  <TextInput
                    type="date"
                    value={day}
                    onChange={(event) => {
                      setDay(event.target.value);
                      change();
                    }}
                  />
                </Field>
                <Field label="Reference (optional)">
                  <TextInput
                    value={reference}
                    maxLength={60}
                    placeholder="HR-2026-014"
                    autoComplete="off"
                    onChange={(event) => {
                      setReference(event.target.value);
                      change();
                    }}
                  />
                </Field>
              </div>
              <ErpSwitch
                label="Print the company details at the top"
                hint="Turn it off for paper that already has your letterhead."
                checked={showHead}
                onChange={setShowHead}
              />
            </div>
          </ErpSection>
        </ErpStack>
        <section aria-label="The letter" className="min-w-0">
          <LetterPaper
            ref={paper}
            letter={letter}
            date={date}
            reference={reference.trim()}
            head={head}
            showHead={showHead}
            onPickBlank={
              words
                ? undefined
                : (label) => goTo(variables.find((variable) => variable.label === label)?.key)
            }
          />
        </section>
      </ErpColumns>
      {prompt}
    </ErpStack>
  );
}
