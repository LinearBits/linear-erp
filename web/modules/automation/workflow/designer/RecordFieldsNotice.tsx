import { Hint } from '@linearbits/sdk/ui';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { entityNoun } from '@erp/kit/entity';
import { useStepScope } from './stepScope';

/** Why the fields of the record are not listed, where somebody is about to choose one. */
export function RecordFieldsNotice() {
  const { state, retry, fields, startedFor, called, results } = useStepScope();
  if (state === 'loading') return <Hint>Loading the fields…</Hint>;
  if (state === 'failed')
    return <LoadFailed quiet what="the fields of the record" onRetry={retry} />;
  if (state !== 'none' || results.some((step) => step.recordType)) return null;
  if (fields.length > 0)
    return (
      <Hint>
        This workflow starts for any kind of record. Choose the kind in the first step to pick from
        its fields here.
      </Hint>
    );
  return (
    <Hint>
      {startedFor
        ? `Somebody starts this workflow for a certain ${entityNoun(startedFor)}. To use its fields here, a step before this one has to look it up: the first step offers to add it.`
        : called
          ? 'Another system starts this workflow with data of its own. Its first step tells developers how to read that here.'
          : 'This workflow starts without a record. Find one in an earlier step to use its fields.'}
    </Hint>
  );
}
