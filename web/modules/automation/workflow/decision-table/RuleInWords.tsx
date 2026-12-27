import { useMemo } from 'react';
import { TreeSentences } from '../decision-graph/TreeSentences';
import type { TraceStep } from '../decision-graph/trace';
import type { RuleVocabulary } from '../lib/ruleFields';
import { matchedRows } from '../lib/ruleTrials';
import { RuleSentences } from './RuleSentences';
import { wordsFor } from './ruleChanges';
import { StoredTableView } from './StoredTableView';
import { openDocument } from './useTableDraft';

/** A stored decision, a table or a tree, read out. `trace` marks the rows that decided in a run of it. */
export function RuleInWords({
  content,
  words,
  label,
  trace,
}: {
  readonly content: unknown;
  readonly words: RuleVocabulary;
  readonly label?: string | undefined;
  readonly trace?: readonly TraceStep[] | undefined;
}) {
  const opened = useMemo(() => openDocument(content), [content]);
  const known = useMemo(() => wordsFor(words, [opened]), [words, opened]);
  if (opened.locked) return <StoredTableView locked={opened.locked} />;
  return opened.graph ? (
    <TreeSentences graph={opened.graph} words={known} trace={trace} />
  ) : (
    <RuleSentences
      doc={opened.doc}
      words={known}
      label={label}
      matched={trace && matchedRows(trace)}
    />
  );
}
