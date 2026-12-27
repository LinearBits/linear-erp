import { useState } from 'react';
import { Btn, Field, TextInput } from '@linearbits/sdk/ui';
import { AdvancedOptions } from '@erp/components/AdvancedOptions';
import { Sheet, SheetCancel } from '@erp/components/Sheet';
import {
  FILL_PREFIX,
  kindWords,
  type RuleField,
  type RuleFieldGroup,
  type RuleVocabulary,
} from '../lib/ruleFields';
import { ChooserList, type ChooserGroup } from './ChooserList';
import type { ColumnSide } from './gridEdit';
import { isField, reservedPart } from './literals';

const fieldName = (raw: string) => raw.trim().replaceAll(/\s+/g, '_');

/** Why a name typed by hand cannot be a column, or null. */
export function nameProblem(raw: string, used: readonly string[]): string | null {
  const name = fieldName(raw);
  if (name === '') return null;
  if (used.includes(name)) return `${name} is a column already.`;
  const reserved = reservedPart(name);
  if (reserved) return `${reserved} has a meaning of its own in rules. Use another name.`;
  return isField(name)
    ? null
    : 'Use letters, digits and underscores, starting with a letter, as in order_total.';
}

/** A field that is not in the list, typed by the name rules know it under. */
function OtherName({
  used,
  onUse,
}: {
  readonly used: readonly string[];
  readonly onUse: (name: string) => void;
}) {
  const [name, setName] = useState('');
  const problem = nameProblem(name, used);
  const use = () => {
    if (name.trim() && !problem) onUse(fieldName(name));
  };
  return (
    <div className="flex items-end gap-2">
      <Field
        label="Name of a field that is not listed"
        hint="For a workflow or an app that sends more than the list shows."
        error={problem}
        className="min-w-0 flex-1"
      >
        <TextInput
          value={name}
          spellCheck={false}
          autoCapitalize="none"
          placeholder="order_total"
          onChange={(event) => setName(event.target.value)}
          onKeyDown={(event) => {
            if (event.key !== 'Enter') return;
            event.preventDefault();
            use();
          }}
        />
      </Field>
      <Btn disabled={!name.trim() || problem !== null} onClick={use}>
        Use this name
      </Btn>
    </div>
  );
}

const groupOf = (
  group: Pick<RuleFieldGroup, 'name' | 'label' | 'fields'>,
  used: readonly string[],
): ChooserGroup => ({
  key: `${group.name}|${group.label}`,
  label: group.label,
  items: group.fields.map((field: RuleField) => ({
    key: field.path,
    label: field.label,
    hint: kindWords(field),
    description: field.description,
    taken: used.includes(field.path) ? 'In the table' : undefined,
  })),
});

/**
 * Chooses the field a column of a rule reads or answers, by its label, in
 * groups. `replace` is the column that is to read another field.
 */
export function FieldChooserSheet({
  open,
  side,
  words,
  used,
  replace,
  onChoose,
  onClose,
}: {
  readonly open: boolean;
  readonly side: ColumnSide;
  readonly words: RuleVocabulary;
  readonly used: readonly string[];
  readonly replace?: string | undefined;
  readonly onChoose: (path: string) => void;
  readonly onClose: () => void;
}) {
  const fills = side === 'output' && words.hook;
  const groups =
    side === 'input'
      ? words.reads.map((group) => groupOf(group, used))
      : [
          groupOf(
            {
              name: '',
              label: fills ? 'Fields it can fill in' : 'What the rule answers',
              fields: fills
                ? words.answers.filter((field) => field.path.startsWith(FILL_PREFIX))
                : words.answers,
            },
            used,
          ),
        ].filter((group) => group.items.length > 0);
  const title =
    side === 'input'
      ? replace
        ? 'Look at another field'
        : 'What should the rule look at?'
      : fills
        ? 'Which field should the rule fill in?'
        : 'What should the rule answer?';
  return (
    <Sheet
      open={open}
      onClose={onClose}
      title={title}
      subtitle={
        side === 'input'
          ? 'The field becomes a column. Each row says what the field must be.'
          : 'The field becomes a column. Each row says what goes into it.'
      }
      footer={<SheetCancel>Cancel</SheetCancel>}
    >
      {groups.length > 0 && (
        <ChooserList search="Find a field" groups={groups} onChoose={onChoose} />
      )}
      {words.loose &&
        (groups.length > 0 ? (
          <AdvancedOptions reveal={false}>
            <OtherName used={used} onUse={onChoose} />
          </AdvancedOptions>
        ) : (
          <OtherName used={used} onUse={onChoose} />
        ))}
    </Sheet>
  );
}
