import { type ErpRecord } from '@erp/kit/entity';
import { callErpFunction, listEntities } from '@erp-platform/api/client';
import { useReviewResource } from '@erp/components/useReviewResource';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { newestFirst, type InboxBox } from '../lib/approvalInbox';
import type { StandInList } from '../lib/standIns';

const FIELDS = [
  'id',
  'entity_type',
  'entity_id',
  'status',
  'current_level',
  'chain',
  'approvals',
  'required_approvers',
  'raw_payload',
  'can_self_approve',
  'decides_for',
  'created_at',
  'updated_at',
];
export const WAITING_SIZE = 100;

/** Who decides for whom, for somebody who may decide requests. */
export function useStandIns(canApprove: boolean) {
  return useErpResource(canApprove ? 'operations:inbox:stand-ins' : null, (signal) =>
    callErpFunction<StandInList>('listApprovalStandIns', {}, signal),
  );
}

export function useInboxReads(canView: boolean, box: InboxBox) {
  const waiting = useReviewResource(canView ? 'operations:inbox:waiting' : null, (signal) =>
    listEntities('ApprovalWorkflow', {
      page: 1,
      size: WAITING_SIZE,
      sort: '-created_at',
      filter: { status: 'pending' },
      fields: FIELDS,
      signal,
    }),
  );
  const decided = useReviewResource(
    canView && box === 'decided' ? 'operations:inbox:decided' : null,
    (signal) =>
      listEntities('ApprovalWorkflow', {
        page: 1,
        size: 50,
        sort: '-updated_at',
        filter: { status: { $in: ['approved', 'rejected', 'cancelled'] } },
        fields: FIELDS,
        signal,
      }),
  );
  const mine = useReviewResource(box === 'mine' ? 'operations:inbox:mine' : null, (signal) =>
    Promise.all(
      ['pending', 'approved', 'rejected', 'cancelled'].map((status) =>
        callErpFunction<{ readonly items?: readonly ErpRecord[] | null } | null>(
          'getMyApprovalRequests',
          { status },
          signal,
        ),
      ),
    ).then((pages) => newestFirst(pages.flatMap((p) => p?.items ?? []))),
  );
  return { waiting, decided, mine };
}
