import { chromeText, cn, Notice } from '@linearbits/sdk/ui';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { askPairs, pairKey, pairLabel, type PairQuestion } from '../lib/duties';

/**
 * Warns when the roles somebody is about to get, or a role being written, put
 * two permissions in one pair of hands that the company keeps apart. It never
 * stops anybody: `question` is null while there is nothing to ask about.
 */
export function PairWarning({
  question,
  who,
}: {
  readonly question: PairQuestion | null;
  /** Starts the sentence: "They", "This role". */
  readonly who: string;
}) {
  const answer = useErpResource(
    question ? `access:duties:ask:${JSON.stringify(question)}` : null,
    (signal) => askPairs(question ?? {}, signal),
  );
  const pairs = question ? (answer.data?.pairs ?? []) : [];
  if (question && answer.error && !answer.data) {
    return (
      <p role="status" className={cn(chromeText.xs, 'text-ink3')}>
        Could not check this against the permissions your company keeps apart.
      </p>
    );
  }
  return (
    <div aria-live="polite">
      {pairs.length > 0 && (
        <Notice
          badge="Check this"
          badgeTone="warning"
          compact
          title={`${who} could do two things your company keeps apart`}
          description={
            <ul className="flex flex-col gap-1">
              {pairs.map((pair) => (
                <li key={pairKey(pair)}>
                  <span className="font-medium">{pairLabel(pair)}</span>
                  {pair.reason && ` ${pair.reason}`}
                </li>
              ))}
            </ul>
          }
        />
      )}
    </div>
  );
}
