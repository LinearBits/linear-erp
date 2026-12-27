import { PencilIcon, PlusIcon, Trash2Icon } from 'lucide-react';
import { Btn, chromeText, cn, focusRing, InfoTooltip } from '@linearbits/sdk/ui';
import { ErpMenu } from '@erp/components/ErpMenu';
import {
  ANSWER_ALLOWED,
  ANSWER_MESSAGE,
  ANSWER_ROLE,
  answerLabel,
  FILL_PREFIX,
  readLabel,
  unlistedField,
  type RuleVocabulary,
} from '../lib/ruleFields';
import { cellKey } from './gridCells';
import type { ColumnSide } from './gridEdit';

export const columnLabel = (side: ColumnSide, field: string, words: RuleVocabulary) =>
  side === 'input' ? readLabel(words, field) : answerLabel(words, field);

/** What a rule may answer beside filling in a field, in the words of the menu that adds it. */
const HOOK_ANSWERS = [
  { label: 'Refuse with this message', fields: [ANSWER_ALLOWED, ANSWER_MESSAGE] },
  { label: 'Ask for a role', fields: [ANSWER_ROLE] },
] as const;

const wide = (side: ColumnSide, field: string) =>
  side === 'output' && field === ANSWER_MESSAGE ? 'min-w-[16rem]' : 'min-w-[12rem]';

/** A column's name with what changes it: another field, or no column at all. */
export function ColumnHead({
  side,
  field,
  first,
  words,
  onReplace,
  onRemove,
}: {
  readonly side: ColumnSide;
  readonly field: string;
  readonly first: boolean;
  readonly words: RuleVocabulary;
  readonly onReplace: () => void;
  readonly onRemove?: (() => void) | undefined;
}) {
  const label = columnLabel(side, field, words);
  const known = (side === 'input' ? words.readByPath : words.answerByPath).get(field);
  const fixed = words.hook && side === 'output' && !field.startsWith(FILL_PREFIX);
  const button = cn(focusRing, 'rounded-sm p-1 text-ink3 pointer-coarse:p-2.5');
  return (
    <th
      scope="col"
      data-rule-cell={cellKey(0, side, field)}
      className={cn(
        'px-2 py-1.5 text-start align-bottom font-semibold text-ink',
        wide(side, field),
        side === 'output' && first && 'border-s border-edge',
      )}
    >
      <span className="flex items-end justify-between gap-1">
        <span className="flex min-w-0 items-center gap-1 wrap-anywhere">
          {label}
          {known?.description && (
            <InfoTooltip label={`About ${label}`}>{known.description}</InfoTooltip>
          )}
        </span>
        <span className="flex shrink-0 items-center">
          {!fixed && (
            <button
              tabIndex={0}
              type="button"
              aria-label={`Use another field instead of ${label}`}
              title="Use another field"
              className={cn(button, 'hover:text-ink')}
              onClick={onReplace}
            >
              <PencilIcon aria-hidden="true" className="size-3" />
            </button>
          )}
          {onRemove && (
            <button
              tabIndex={0}
              type="button"
              aria-label={`Remove the column ${label}`}
              title="Remove the column"
              className={cn(button, 'hover:text-bad')}
              onClick={onRemove}
            >
              <Trash2Icon aria-hidden="true" className="size-3" />
            </button>
          )}
        </span>
      </span>
    </th>
  );
}

/** The two halves of the table: what must be so, and what then happens. */
export function ColumnGroups({
  conditions,
  answers,
  extra,
}: {
  readonly conditions: number;
  readonly answers: number;
  readonly extra: number;
}) {
  const head = cn(chromeText.xs, 'px-2 pt-2 text-start font-medium text-ink3');
  return (
    <tr>
      <td className="w-10" />
      {conditions > 0 && (
        <th scope="colgroup" colSpan={conditions} className={head}>
          If all of this is so
        </th>
      )}
      {answers > 0 && (
        <th scope="colgroup" colSpan={answers} className={cn(head, 'border-s border-edge')}>
          Then
        </th>
      )}
      <td colSpan={extra} />
    </tr>
  );
}

/** Adds a column of answers: from a menu in plain words for a rule on a record or an action. */
export function AddAnswer({
  words,
  outputs,
  onAdd,
  onChoose,
}: {
  readonly words: RuleVocabulary;
  readonly outputs: readonly string[];
  readonly onAdd: (fields: readonly string[]) => void;
  /** Opens the list of fields. */
  readonly onChoose: () => void;
}) {
  const icon = <PlusIcon aria-hidden="true" className="size-3" />;
  if (!words.hook) {
    return (
      <Btn size="xs" icon={icon} onClick={onChoose}>
        Add an answer
      </Btn>
    );
  }
  const left = HOOK_ANSWERS.map((answer) => ({
    label: answer.label,
    fields: answer.fields.filter((field) => !outputs.includes(field)),
  })).filter((answer) => answer.fields.length > 0);
  const fills = words.loose || words.answers.some((field) => field.path.startsWith(FILL_PREFIX));
  if (left.length === 0 && !fills) return null;
  const item = 'justify-start';
  return (
    <ErpMenu label="Add an answer" text="Add an answer" align="start" icon={icon}>
      {(close) => (
        <div className="flex min-w-48 flex-col">
          {left.map((answer) => (
            <Btn
              key={answer.label}
              size="sm"
              variant="quiet"
              className={item}
              onClick={() => {
                close();
                onAdd(answer.fields);
              }}
            >
              {answer.label}
            </Btn>
          ))}
          {fills && (
            <Btn
              size="sm"
              variant="quiet"
              className={item}
              onClick={() => {
                close();
                onChoose();
              }}
            >
              Fill in a field…
            </Btn>
          )}
        </div>
      )}
    </ErpMenu>
  );
}

/** A column's field, listed or not. */
export const columnField = (side: ColumnSide, field: string, words: RuleVocabulary) => {
  const listed = (side === 'input' ? words.readByPath : words.answerByPath).get(field);
  if (listed) return listed;
  return { ...unlistedField(field.replace(FILL_PREFIX, '')), path: field };
};
