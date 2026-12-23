import { Btn, Notice } from '@linearbits/sdk/ui';
import { dayMediumLabel } from '@erp/kit/days';
import { myStandIns, type StandIn, type StandInList } from '../lib/standIns';

const names = (rows: readonly StandIn[], who: 'approver_name' | 'stand_in_name') =>
  rows.map((row) => `${row[who]} until ${dayMediumLabel(row.ends_on)}`).join(', ');

/** Says whose requests the viewer decides these days, and who decides theirs. */
export function StandInNotice({
  list,
  userId,
  onOpen,
}: {
  readonly list: StandInList | undefined;
  readonly userId: string;
  readonly onOpen: () => void;
}) {
  const { decidesFor, decidedBy } = myStandIns(list, userId);
  const actions = (
    <Btn size="xs" variant="quiet" onClick={onOpen}>
      See stand-ins
    </Btn>
  );
  return (
    <>
      {decidesFor.length > 0 && (
        <Notice
          badge="Stand-in"
          badgeTone="default"
          title={`You decide for ${names(decidesFor, 'approver_name')}`}
          description="Requests that wait for them are yours to decide too. The decision says you made it for them."
          actions={actions}
          compact
        />
      )}
      {decidedBy.length > 0 && (
        <Notice
          badge="Stand-in"
          badgeTone="default"
          title={`${names(decidedBy, 'stand_in_name')} ${decidedBy.length === 1 ? 'decides' : 'decide'} for you`}
          description="You can still decide your requests yourself, or hand it back early."
          actions={actions}
          compact
        />
      )}
    </>
  );
}
