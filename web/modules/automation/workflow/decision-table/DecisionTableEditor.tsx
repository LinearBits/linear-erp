import { Accordion, AccordionItem, cn, Field, INPUT_CLS, TextInput } from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import type { RuleOption, RuleVocabulary } from '../lib/ruleFields';
import { DecisionTableGrid } from './DecisionTableGrid';
import { ForDevelopers } from './ForDevelopers';
import type { DecisionTableDoc, HitPolicy } from './model';
import type { TableProblem } from './problems';
import { RuleSentences } from './RuleSentences';

const SEVERAL: readonly { readonly value: HitPolicy; readonly label: string }[] = [
  { value: 'first', label: 'Only the first one answers' },
  { value: 'collect', label: 'All of them answer' },
];

/** The name of a table, and what happens when several of its rows fit. */
export function TableSettings({
  name,
  nameLabel,
  nameHint,
  doc,
  severalRows,
  onNameChange,
  onChange,
}: {
  readonly name: string;
  readonly nameLabel: string;
  readonly nameHint?: string | undefined;
  readonly doc: DecisionTableDoc | null;
  /** Several rows may answer; a rule that is asked for one decision takes the first. */
  readonly severalRows: boolean;
  readonly onNameChange: (name: string) => void;
  readonly onChange: (doc: DecisionTableDoc) => void;
}) {
  return (
    <div className="flex flex-wrap items-start gap-3">
      <Field
        label={nameLabel}
        hint={nameHint}
        required
        error={name.trim() === '' ? 'Give it a name.' : null}
        className="min-w-[min(16rem,100%)] flex-1"
      >
        <TextInput value={name} onChange={(event) => onNameChange(event.target.value)} />
      </Field>
      {doc && (severalRows || doc.hitPolicy === 'collect') && (
        <Field label="When several rows fit" className="w-full sm:w-60">
          <select
            className={cn(INPUT_CLS, 'erp-select')}
            value={doc.hitPolicy}
            onChange={(event) =>
              onChange({
                ...doc,
                hitPolicy: event.target.value === 'collect' ? 'collect' : 'first',
              })
            }
          >
            {SEVERAL.map((option) => (
              <option key={option.value} value={option.value}>
                {option.label}
              </option>
            ))}
          </select>
        </Field>
      )}
    </div>
  );
}

/**
 * The editor of one decision table: the grid, the rule read out in words, and
 * what only somebody who writes expressions needs.
 */
export function DecisionTableEditor({
  name,
  doc,
  words,
  roles,
  matched,
  problems,
  goTo,
  onArrived,
  onChange,
  onJsonPending,
}: {
  readonly name: string;
  readonly doc: DecisionTableDoc;
  readonly words: RuleVocabulary;
  readonly roles: readonly RuleOption[];
  readonly matched?: ReadonlySet<string> | undefined;
  readonly problems?: readonly TableProblem[] | undefined;
  readonly goTo?: TableProblem | null | undefined;
  readonly onArrived?: (() => void) | undefined;
  readonly onChange: (doc: DecisionTableDoc) => void;
  readonly onJsonPending: (pending: boolean) => void;
}) {
  return (
    <ErpStack tight>
      <DecisionTableGrid
        doc={doc}
        words={words}
        roles={roles}
        matched={matched}
        problems={problems}
        goTo={goTo}
        onArrived={onArrived}
        onChange={onChange}
      />
      <Accordion>
        <AccordionItem title="Read the rule in words">
          <RuleSentences doc={doc} words={words} matched={matched} />
        </AccordionItem>
      </Accordion>
      <ForDevelopers
        name={name}
        doc={doc}
        words={words}
        onChange={onChange}
        onPending={onJsonPending}
      />
    </ErpStack>
  );
}
