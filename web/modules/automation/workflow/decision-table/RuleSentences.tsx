import { useState } from 'react';
import { Btn, Chip, chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { countOf } from '@erp/kit/format';
import type { RuleVocabulary } from '../lib/ruleFields';
import { rowMark } from './gridCells';
import type { DecisionTableDoc } from './model';
import { useRecordNames } from './useRecordNames';
import { rowWords } from './words';

const SHOWN = 12;

/**
 * A decision table read out row by row, for whoever only reads it: "If Total
 * is at least 1,000: refuse it with …". `matched` marks the rows that decided.
 */
export function RuleSentences({
  doc,
  words,
  matched,
  label = 'The rule in words',
}: {
  readonly doc: DecisionTableDoc;
  readonly words: RuleVocabulary;
  readonly matched?: ReadonlySet<string> | undefined;
  readonly label?: string | undefined;
}) {
  const names = useRecordNames(doc, words);
  const [all, setAll] = useState(false);
  if (doc.rules.length === 0) {
    return (
      <p className={cn(chromeText.sm, 'm-0 text-ink3')}>
        This table has no rows yet, so it decides nothing.
      </p>
    );
  }
  const decidedBelow = doc.rules.slice(SHOWN).some((row) => matched?.has(row.id));
  const rows = all || decidedBelow ? doc.rules : doc.rules.slice(0, SHOWN);
  const hidden = doc.rules.length - rows.length;
  return (
    <div className="space-y-2">
      <p className={cn(chromeText.xs, 'm-0 text-ink3')}>
        {doc.hitPolicy === 'first'
          ? 'Read from the top. The first row that fits decides, and the rest are not asked.'
          : 'Every row that fits adds its answer.'}
      </p>
      <ol aria-label={label} className="m-0 grid list-none gap-1 p-0">
        {rows.map((row, index) => {
          const { when, then } = rowWords(doc, index, words, names);
          const decided = matched?.has(row.id) === true;
          return (
            <li
              key={row.id}
              {...rowMark(index + 1)}
              tabIndex={-1}
              className={cn(
                RADIUS_CTRL,
                'flex items-start gap-2.5 border px-2.5 py-2 text-sm outline-none',
                decided ? 'border-good/50 bg-goodbg/50' : 'border-edge bg-panel',
              )}
            >
              <span className={cn(chromeText.xs, 'erp-num mt-0.5 w-5 shrink-0 text-end text-ink3')}>
                {index + 1}
              </span>
              <span className="min-w-0 flex-1 wrap-anywhere">
                <span className="text-ink2">{when}: </span>
                <span className="font-medium text-ink">{then}</span>
                {row.description?.trim() && (
                  <span className={cn(chromeText.xs, 'mt-0.5 block text-ink3')}>
                    {row.description.trim()}
                  </span>
                )}
              </span>
              {decided && <Chip tone="good">Decided</Chip>}
            </li>
          );
        })}
      </ol>
      {hidden > 0 && (
        <Btn size="xs" variant="quiet" onClick={() => setAll(true)}>
          Show {countOf(hidden, 'more row')}
        </Btn>
      )}
    </div>
  );
}
