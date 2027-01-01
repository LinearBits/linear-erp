import { useId, useRef, useState, type FormEvent } from 'react';
import { ArrowRightIcon, Table2Icon } from 'lucide-react';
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
import { ErpDialog, ErpDialogCancel } from '@erp/components/ErpDialog';
import { ErpStack } from '@erp/components/PageKit';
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
    <ErpDialog
      open
      size="xlarge"
      padded={false}
      leading={
        <span className="grid size-8 place-items-center rounded-[var(--radius)] border border-border-default bg-surface-100 text-ink2">
          <Table2Icon className="size-4" aria-hidden="true" />
        </span>
      }
      onClose={onClose}
      dirty={name.trim() !== '' || typedSlug !== null}
      onSubmitShortcut={() => formRef.current?.requestSubmit()}
      title="New table for workflows"
      subtitle="A workflow asks it a question, such as which carrier takes a parcel, and goes on with the answer."
      className="md:max-w-[min(66rem,calc(100vw-2rem))]"
      footer={
        <>
          <ErpDialogCancel />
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
      <form
        ref={formRef}
        id={formId}
        onSubmit={submit}
        noValidate
        className="grid min-h-0 flex-1 grid-cols-1 divide-y divide-border-default md:grid-cols-2 md:divide-x md:divide-y-0 md:overflow-hidden"
      >
        <ErpStack className="min-w-0 p-4 sm:p-5 md:overflow-y-auto">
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
        <div className="min-w-0 bg-surface-75/40 p-4 sm:p-5 md:overflow-y-auto">
          <ChoiceCards
            label="What do you start from?"
            value={starter}
            choices={STARTS}
            onChange={setStarter}
          />
        </div>
      </form>
    </ErpDialog>
  );
}
