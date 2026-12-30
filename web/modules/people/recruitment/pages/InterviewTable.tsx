import type { ComponentProps } from 'react';
import { Link2Icon, Link2OffIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { formatDateTime, formatDecimal } from '@erp/kit/format';
import { DataTable, type DataTableColumn } from '@erp/components/DataTable';
import { Timestamp } from '@erp/components/Timestamp';
import {
  endInterviewSession,
  reopenInterviewSession,
  setInterviewGuestLink,
  type InterviewSession,
} from '../lib/data';
import { guestLinkActive, guestLinkLabel, isLiveSession } from '../lib/interviews';
import type { Application } from '../lib/pipeline';
import { MAX_SCORE, recommendationLabel, summarizeRubric } from '../lib/scorecard';
import { SessionStatusChip } from '../components/InterviewParts';

/** Runs one room action (`action` names it while it saves) and reports `done` once it saves. */
type RoomAction = (
  session: InterviewSession,
  action: 'link' | 'status',
  work: () => Promise<unknown>,
  done: string,
) => void;

function scoreColumns(): DataTableColumn<InterviewSession>[] {
  return [
    {
      key: 'score',
      header: 'Score',
      align: 'right',
      render: (s) => {
        const average = summarizeRubric(s.rubric).average;
        return average === null ? (
          <span className="text-ink3">—</span>
        ) : (
          <span className="erp-num font-semibold text-[var(--eh-ink)]">
            {`${formatDecimal(average, 1)}/${MAX_SCORE}`}
          </span>
        );
      },
    },
    {
      key: 'recommendation',
      header: 'Recommendation',
      render: (s) => (
        <span className={recommendationLabel(s.recommendation) ? 'text-ink2' : 'text-ink3'}>
          {recommendationLabel(s.recommendation) || '—'}
        </span>
      ),
    },
  ];
}

/** The interviews list as a table: one row per room, with its guest link and end/reopen actions. */
export function InterviewTable({
  rows,
  linked,
  canEdit,
  working,
  showScores,
  activeKey,
  onAct,
  onOpen,
  loading,
  failed,
  empty,
}: {
  readonly rows: readonly InterviewSession[];
  readonly linked: ReadonlyMap<string, Application> | undefined;
  readonly canEdit: boolean;
  /** The `<room id>:<action>` saving now; every action waits while one runs. */
  readonly working: string | null;
  /** Adds the scorecard's average and recommendation. */
  readonly showScores: boolean;
  /** The row under the keyboard cursor. */
  readonly activeKey: string | null;
  readonly onAct: RoomAction;
  readonly onOpen: (id: string) => void;
  readonly loading: boolean;
  readonly failed: boolean;
  readonly empty: ComponentProps<typeof DataTable<InterviewSession>>['empty'];
}) {
  const columns: DataTableColumn<InterviewSession>[] = [
    {
      key: 'title',
      header: 'Interview',
      render: (s) => {
        const app = s.jobApplicationId ? linked?.get(s.jobApplicationId) : undefined;
        return (
          <span className="flex min-w-0 flex-col">
            <span className="truncate font-medium text-ink">{s.title}</span>
            <span className={cn(chromeText.xs, 'truncate text-ink3')}>
              {s.jobApplicationId
                ? (app?.candidate ?? 'Linked application')
                : 'No candidate linked'}
            </span>
          </span>
        );
      },
    },
    {
      key: 'status',
      header: 'Status',
      render: (s) => <SessionStatusChip live={isLiveSession(s)} />,
    },
    ...(showScores ? scoreColumns() : []),
    {
      key: 'guest',
      header: 'Guest link',
      render: (s) =>
        guestLinkActive(s) ? (
          <span className="inline-flex items-center gap-1 text-ink2">
            <Link2Icon aria-hidden="true" className="size-3.5 text-[var(--eh-ink)]" />
            On
          </span>
        ) : (
          <span className="inline-flex items-center gap-1 text-ink3">
            <Link2OffIcon aria-hidden="true" className="size-3.5" />
            {guestLinkLabel(isLiveSession(s) && s.guestLinkEnabled, s.guestLinkExpiresAt)}
          </span>
        ),
    },
    {
      key: 'updated',
      header: 'Last change',
      render: (s) =>
        formatDateTime(s.updatedAt) ? (
          <Timestamp value={s.updatedAt} show="relative" className="whitespace-nowrap" />
        ) : (
          <span className="text-ink3">—</span>
        ),
    },
    {
      key: 'actions',
      header: 'Actions',
      headerHidden: true,
      align: 'right',
      render: (s) =>
        canEdit ? (
          <span className="inline-flex justify-end gap-1" data-print="hide">
            <Btn
              variant="quiet"
              size="xs"
              loading={working === `${s.id}:link`}
              disabled={working !== null && working !== `${s.id}:link`}
              aria-label={`${s.guestLinkEnabled ? 'Turn off' : 'Turn on'} the guest link for ${s.title}`}
              onClick={() =>
                onAct(
                  s,
                  'link',
                  () => setInterviewGuestLink(s.id, !s.guestLinkEnabled),
                  s.guestLinkEnabled
                    ? 'Guest link off: guests are removed from the room'
                    : 'Guest link on',
                )
              }
            >
              {s.guestLinkEnabled ? 'Link off' : 'Link on'}
            </Btn>
            <Btn
              variant={isLiveSession(s) ? 'ghost' : 'quiet'}
              size="xs"
              loading={working === `${s.id}:status`}
              disabled={working !== null && working !== `${s.id}:status`}
              onClick={() =>
                onAct(
                  s,
                  'status',
                  () =>
                    isLiveSession(s) ? endInterviewSession(s.id) : reopenInterviewSession(s.id),
                  isLiveSession(s) ? 'Interview ended' : 'Interview reopened',
                )
              }
            >
              {isLiveSession(s) ? 'End' : 'Reopen'}
            </Btn>
          </span>
        ) : null,
    },
  ];

  return (
    <DataTable
      label="Interview rooms"
      columns={columns}
      rows={rows}
      rowKey={(s) => s.id}
      loading={loading}
      failed={failed}
      onRowActivate={(s) => onOpen(s.id)}
      activeKey={activeKey}
      empty={empty}
    />
  );
}
