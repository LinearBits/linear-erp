import { useMemo } from 'react';
import { Chip, chromeText, cn } from '@linearbits/sdk/ui';
import type { DecisionTableRow } from '../lib/logicStudio';
import type { RuleVersion } from '../lib/ruleBundle';
import type { RuleVocabulary } from '../lib/ruleFields';
import { stepChanges, type RuleStep } from '../lib/ruleSteps';
import {
  recordsIn,
  ruleChanges,
  spokenRule,
  wordsFor,
  type RuleChange,
  type SpokenLine,
} from './ruleChanges';
import { useNamesOf } from './useRecordNames';
import { openDocument } from './useTableDraft';
import type { RecordNames } from './words';

type Table = Pick<DecisionTableRow, 'name' | 'content'>;

const KINDS = {
  added: { label: 'New', tone: 'good' },
  removed: { label: 'Gone', tone: 'bad' },
  changed: { label: 'Changed', tone: 'warn' },
} as const;

function linesOf(
  tables: readonly Table[],
  words: RuleVocabulary,
  names: RecordNames,
): readonly (readonly SpokenLine[])[] {
  return tables.map(({ content }) => spokenRule(openDocument(content), words, names));
}

/** The later tables of a rule against the ones before them, in the order the rule reads them. */
function tableChanges(
  before: readonly Table[],
  after: readonly Table[],
  words: RuleVocabulary,
  names: RecordNames,
): RuleChange[] {
  const old = linesOf(before, words, names);
  const next = linesOf(after, words, names);
  const count = Math.max(old.length, next.length);
  return Array.from({ length: count }, (_, index) => {
    const [was, is] = [before[index], after[index]];
    const renamed: RuleChange[] =
      was && is && was.name !== is.name
        ? [{ kind: 'changed', place: 'Name', before: was.name, after: is.name }]
        : [];
    return [...renamed, ...ruleChanges(old[index] ?? [], next[index] ?? [])];
  }).flat();
}

const NO_STEPS: readonly RuleStep[] = [];

/** What a version of a rule changes against another one, line by line in words. */
export function RuleChangeList({
  before,
  after,
  words,
  steps = NO_STEPS,
  same = 'It says the same.',
}: {
  readonly before: RuleVersion;
  readonly after: RuleVersion;
  readonly words: RuleVocabulary;
  /** What the steps around the table do, for a rule that has them. */
  readonly steps?: readonly RuleStep[] | undefined;
  /** What to say when nothing is different. */
  readonly same?: string | undefined;
}) {
  const { known, records } = useMemo(() => {
    const opened = [...before.tables, ...after.tables].map(({ content }) => openDocument(content));
    const all = wordsFor(words, opened);
    return { known: all, records: recordsIn(opened, all) };
  }, [before, after, words]);
  const names = useNamesOf(records);
  const changes = useMemo(
    () => [
      ...tableChanges(before.tables, after.tables, known, names),
      ...(steps.length > 0 ? stepChanges(before.nodes, after.nodes, steps) : []),
    ],
    [before, after, known, names, steps],
  );
  if (changes.length === 0) {
    return <p className={cn(chromeText.sm, 'm-0 text-ink3')}>{same}</p>;
  }
  return (
    <ul aria-label="What changes" className="m-0 grid list-none gap-2 p-0">
      {changes.map((change, index) => (
        <li key={`${change.kind}:${change.place}:${index}`} className="space-y-1 text-sm">
          <p className="m-0 flex flex-wrap items-center gap-2">
            <Chip tone={KINDS[change.kind].tone} icon={null}>
              {KINDS[change.kind].label}
            </Chip>
            <span className="font-medium text-ink">{change.place}</span>
          </p>
          {change.before !== undefined && (
            <p className="m-0 wrap-anywhere text-ink3">
              {change.after === undefined ? '' : 'Was: '}
              {change.before}
            </p>
          )}
          {change.after !== undefined && (
            <p className="m-0 wrap-anywhere text-ink">
              {change.before === undefined ? '' : 'Becomes: '}
              {change.after}
            </p>
          )}
        </li>
      ))}
    </ul>
  );
}
