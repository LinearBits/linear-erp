import { useEffect, useRef, useState } from 'react';
import { BookmarkPlusIcon, SparklesIcon } from 'lucide-react';
import {
  RecordTemplateDialog,
  type RecordTemplateDialogProps,
} from '@linearbits/shared/templates/ui';
import {
  Accordion,
  AccordionItem,
  Btn,
  cn,
  Field,
  INPUT_CLS,
  TextInput,
  useToast,
} from '@linearbits/sdk/ui';
import { ErpStack } from '@erp/components/PageKit';
import { countOf } from '@erp/kit/format';
import type { RuleOption, RuleVocabulary } from '../lib/ruleFields';
import { DecisionTableGrid } from './DecisionTableGrid';
import { ForDevelopers } from './ForDevelopers';
import type { DecisionTableDoc, HitPolicy } from './model';
import type { TableProblem } from './problems';
import { RuleSentences } from './RuleSentences';
import { TableStarterSheet } from './TableStarterSheet';
import { useTableStarters, type TableStarter } from './useTableStarters';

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
  onNameChange,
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
  readonly onNameChange?: ((name: string) => void) | undefined;
  readonly onChange: (doc: DecisionTableDoc) => void;
  readonly onJsonPending: (pending: boolean) => void;
}) {
  const toast = useToast();
  const starters = useTableStarters();
  const [galleryOpen, setGalleryOpen] = useState(false);
  // The template being saved: the table in the grid, or one of the person's own.
  const [keeping, setKeeping] = useState<Pick<TableStarter, 'payload'> & Partial<TableStarter>>();

  const live = useRef(true);
  useEffect(() => {
    live.current = true;
    return () => {
      live.current = false;
    };
  }, []);

  const applyStarter = (starter: TableStarter) => {
    const before = { doc, name };
    if (onNameChange && !name.trim()) onNameChange(starter.title);
    onChange(starter.payload.doc);
    starters.view.library.markUsed(starter.id);
    setGalleryOpen(false);
    toast.push(`${starter.title} is in the grid.`, 'success', {
      label: 'Undo',
      onClick: () => {
        // Another table may be in the editor by now: this grid is gone then.
        if (!live.current) return;
        onNameChange?.(before.name);
        onChange(before.doc);
      },
    });
  };

  const keep: RecordTemplateDialogProps['onSave'] = ({ title, keys }) => {
    if (!keeping) return;
    if (!keys.includes('rows')) throw new Error('Keep the rows. A table template is made of them.');
    const { id, description, category, payload } = keeping;
    starters.view.library.save({
      id,
      title,
      description,
      category,
      payload: { ...payload, scenario: keys.includes('scenario') ? payload.scenario : '{}' },
    });
    toast.push(`${title} is in your ready tables.`, 'success');
  };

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
        extraActions={
          <>
            <Btn
              size="xs"
              variant="quiet"
              icon={<SparklesIcon className="size-3" aria-hidden="true" />}
              onClick={() => setGalleryOpen(true)}
            >
              Ready tables
            </Btn>
            <Btn
              size="xs"
              variant="quiet"
              icon={<BookmarkPlusIcon className="size-3" aria-hidden="true" />}
              onClick={() => setKeeping({ title: name.trim(), payload: { doc, scenario: '{}' } })}
            >
              Save as template
            </Btn>
          </>
        }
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
      <TableStarterSheet
        open={galleryOpen}
        starters={starters}
        onClose={() => setGalleryOpen(false)}
        onPick={applyStarter}
        onEdit={setKeeping}
      />
      {keeping && (
        <RecordTemplateDialog
          open
          noun="decision table"
          suggestedTitle={keeping.title ?? ''}
          fields={[
            {
              key: 'rows',
              label: 'Columns and rows',
              display: countOf(keeping.payload.doc.rules.length, 'row'),
              keep: true,
            },
            {
              key: 'scenario',
              label: 'Test scenario',
              display: keeping.payload.scenario.replace(/\s+/g, ' '),
              keep: true,
            },
          ]}
          onSave={keep}
          onClose={() => setKeeping(undefined)}
        />
      )}
    </ErpStack>
  );
}
