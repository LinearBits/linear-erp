import { useMemo } from 'react';
import { chromeText, cn } from '@linearbits/sdk/ui';
import { useNamesOf } from '../decision-table/useRecordNames';
import { useAutomationCatalog } from '../lib/automationCatalog';
import { namedBySteps, openVersion, workflowChanges } from '../lib/workflowChanges';
import { ChangeItem } from './ChangeItem';

/** What one version of a workflow does otherwise than another, step by step; the whole of it where nothing ran before. */
export function WorkflowChangeList({
  before,
  after,
}: {
  /** What the version that runs keeps; undefined when none was published. */
  readonly before: unknown;
  readonly after: unknown;
}) {
  const catalog = useAutomationCatalog();
  const { was, is, named } = useMemo(() => {
    const [old, next] = [openVersion(before), openVersion(after)];
    return { was: old, is: next, named: [...namedBySteps(old), ...namedBySteps(next)] };
  }, [after, before]);
  const people = useNamesOf(named);
  const changes = useMemo(() => {
    const { decisionTables = [], edgeFunctions = [] } = catalog.data ?? {};
    const names = new Map([
      ...decisionTables.map(({ id, name }) => [id, name] as const),
      ...people,
    ]);
    for (const { id, name } of edgeFunctions) names.set(id, name).set(name, name);
    return is && workflowChanges(was, is, names);
  }, [catalog.data, is, people, was]);

  if (!changes) {
    return (
      <p className={cn(chromeText.sm, 'm-0 text-ink3')}>This version cannot be shown in words.</p>
    );
  }
  if (changes.length === 0) {
    return <p className={cn(chromeText.sm, 'm-0 text-ink3')}>It does the same as what runs now.</p>;
  }
  return (
    <div className="flex flex-col gap-2">
      {!was && (
        <p className={cn(chromeText.sm, 'm-0 text-ink2')}>
          Nothing runs yet. This is the whole workflow:
        </p>
      )}
      <ul aria-label="What would change" className="m-0 grid list-none gap-3 p-0">
        {changes.map(({ kind, step, setting, before: old, after: next }, index) => (
          <ChangeItem
            key={`${kind}:${step}:${setting ?? ''}:${index}`}
            kind={kind}
            place={
              setting ? (
                <>
                  {step} <span className="font-normal text-ink2">· {setting}</span>
                </>
              ) : (
                step
              )
            }
            before={old}
            after={next}
          />
        ))}
      </ul>
    </div>
  );
}
