import { useId, useRef, useState, type FormEvent } from 'react';
import { ArrowRightIcon } from 'lucide-react';
import {
  Accordion,
  AccordionItem,
  Btn,
  chromeText,
  cn,
  Field,
  LivePreviewBlock,
  SyntaxClauseChip,
  TextInput,
} from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import { Alert } from '../components/Alert';
import { ChoiceCards, type ChoiceCard } from '../components/ChoiceCards';
import { DECISION_TABLE_STARTERS } from '../decision-table/starters';
import { rowsInWords } from '../decision-table/tableInWords';
import { CUSTOM_RULE_PREFIX } from '../lib/logicCatalog';
import { freeTableSlug, isTableSlug, type NewRule } from '../lib/newRule';

const EMPTY = 'empty';
const STARTS: readonly ChoiceCard[] = [
  {
    value: EMPTY,
    label: 'An empty table',
    description: 'One question and one answer, for you to fill in.',
  },
  ...DECISION_TABLE_STARTERS.map(({ id, name, description }) => ({
    value: id,
    label: name,
    description,
  })),
];

/**
 * Names a table of the company's own, which decides where a workflow asks it,
 * and says what it starts from. Nothing is stored until it is saved.
 */
export function CreateCustomTableSheet({
  takenKeys,
  onCreate,
  onClose,
}: {
  readonly takenKeys: ReadonlySet<string>;
  readonly onCreate: (ruleKey: string, rule: NewRule) => void;
  readonly onClose: () => void;
}) {
  const formId = useId();
  const formRef = useRef<HTMLFormElement>(null);
  const [name, setName] = useState('');
  const [typedSlug, setTypedSlug] = useState<string | null>(null);
  const [starter, setStarter] = useState(EMPTY);
  const [tried, setTried] = useState(false);

  const slug = typedSlug ?? freeTableSlug(name, takenKeys);
  const ruleKey = `${CUSTOM_RULE_PREFIX}${slug}`;
  const selectedStarter = DECISION_TABLE_STARTERS.find((item) => item.id === starter);
  const slugProblem = !isTableSlug(slug)
    ? 'Use small letters, numbers, dots, hyphens and underscores, and start and end with a letter or a number.'
    : takenKeys.has(ruleKey)
      ? 'Another table has this key.'
      : undefined;

  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (!name.trim() || slugProblem) {
      setTried(true);
      return;
    }
    onCreate(ruleKey, {
      name: name.trim(),
      shape: 'table',
      ...(starter === EMPTY ? {} : { starter }),
    });
  };

  return (
    <Sheet
      open
      onClose={onClose}
      dirty={name.trim() !== '' || typedSlug !== null}
      onSubmitShortcut={() => formRef.current?.requestSubmit()}
      title="New table for workflows"
      subtitle="A workflow asks it a question, such as which carrier takes a parcel, and goes on with the answer."
      footer={
        <>
          <SheetCancel />
          <Btn
            type="submit"
            form={formId}
            variant="primary"
            icon={<ArrowRightIcon aria-hidden="true" className="size-3.5 rtl:-scale-x-100" />}
          >
            Write the table
          </Btn>
        </>
      }
    >
      <form ref={formRef} id={formId} onSubmit={submit} noValidate>
        <ErpStack>
          <Field
            label="What do you call it?"
            required
            error={tried && !name.trim() ? 'Give the table a name.' : undefined}
          >
            <TextInput
              autoFocus
              value={name}
              placeholder="Carrier by weight"
              onChange={({ target }) => setName(target.value)}
            />
          </Field>
          <ChoiceCards
            label="What do you start from?"
            value={starter}
            choices={STARTS}
            onChange={setStarter}
          />
          {selectedStarter && (
            <LivePreviewBlock label="What it decides">
              <ol
                className={cn(chromeText.xs, 'm-0 flex list-decimal flex-col gap-1 ps-5 text-ink2')}
              >
                {rowsInWords(selectedStarter.doc).map((row) => (
                  <li key={row}>{row}</li>
                ))}
              </ol>
            </LivePreviewBlock>
          )}
          <Accordion>
            <AccordionItem title="For developers">
              <Field
                label="Key"
                afterLabel={
                  <SyntaxClauseChip tone={typedSlug === null ? 'accent' : 'muted'}>
                    {typedSlug === null ? 'auto' : 'custom'}
                  </SyntaxClauseChip>
                }
                hint={`Workflows store ${ruleKey}. It cannot be changed later.`}
                error={slugProblem}
              >
                <TextInput
                  className="font-mono"
                  value={slug}
                  onChange={({ target }) => setTypedSlug(target.value.toLowerCase())}
                />
              </Field>
            </AccordionItem>
          </Accordion>
          {tried && slugProblem && (
            <Alert tone="bad">{`The key under “For developers” cannot be used. ${slugProblem}`}</Alert>
          )}
        </ErpStack>
      </form>
    </Sheet>
  );
}
