import { useMemo } from 'react';
import { TreeSentences } from '../decision-graph/TreeSentences';
import type { RuleVocabulary } from '../lib/ruleFields';
import { RuleSentences } from './RuleSentences';
import { wordsFor } from './ruleChanges';
import { StoredTableView } from './StoredTableView';
import { openDocument } from './useTableDraft';

/** A stored decision, a table or a tree, read out. */
export function RuleInWords({
  content,
  words,
  label,
}: {
  readonly content: unknown;
  readonly words: RuleVocabulary;
  readonly label?: string | undefined;
}) {
  const opened = useMemo(() => openDocument(content), [content]);
  const known = useMemo(() => wordsFor(words, [opened]), [words, opened]);
  if (opened.locked) return <StoredTableView locked={opened.locked} />;
  return opened.graph ? (
    <TreeSentences graph={opened.graph} words={known} />
  ) : (
    <RuleSentences doc={opened.doc} words={known} label={label} />
  );
}
