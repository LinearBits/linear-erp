import { pluralNoun } from '@erp/kit/actionRules';
import { entityNoun, humanize } from '@erp/kit/entity';
import { ForRecordSheet } from '../components/ForRecordSheet';
import { isKeptType, useAutomationCatalog } from '../lib/automationCatalog';
import { hasEventOnlyValues } from '../lib/runSubject';
import type { StartSettings } from '../lib/startEvents';

/** Tries a workflow as if a record somebody chooses had just started it. */
export function TestRunSheet({
  open,
  start,
  subject,
  unsaved,
  busy,
  onTest,
  onClose,
}: {
  readonly open: boolean;
  readonly start: StartSettings | undefined;
  /** The kind of record a run is about. */
  readonly subject: string;
  readonly unsaved: boolean;
  readonly busy: boolean;
  readonly onTest: (recordId?: string) => void;
  readonly onClose: () => void;
}) {
  const catalog = useAutomationCatalog();
  const unlisted = isKeptType(catalog.data?.entities, subject);
  const noun = entityNoun(subject);
  const explains = [
    unlisted
      ? `${humanize(pluralNoun(noun))} cannot be chosen here, so the steps run without one: what they read from the ${noun} is empty.`
      : `Runs the steps for the ${noun} you choose, as if it had just started the workflow.`,
    'This is a real run: messages are sent and records change.',
    ...(!unlisted && start && hasEventOnlyValues(start)
      ? ['Values that only come with the real event are empty.']
      : []),
  ];
  return (
    <ForRecordSheet
      open={open}
      title={unlisted ? 'Try it without a record' : 'Try it on a record'}
      entity={subject}
      unlisted={unlisted}
      startLabel={unsaved ? 'Save and test' : 'Test run'}
      explains={explains.join(' ')}
      busy={busy}
      onStart={onTest}
      onWithout={() => onTest()}
      onClose={onClose}
    />
  );
}
