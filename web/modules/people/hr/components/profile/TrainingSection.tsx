import { useMemo } from 'react';
import { useNavigate } from 'react-router-dom';
import { GraduationCapIcon } from 'lucide-react';
import { Meter } from '@linearbits/sdk/ui';
import { isoDayOf, localIsoDay } from '@erp/kit/days';
import type { ErpRecord } from '@erp/kit/entity';
import { formatCount, formatQuantity } from '@erp/kit/format';
import { renewedCompletions } from '@erp/kit/trainingRenewals';
import { DataTable } from '@erp/components/DataTable';
import { ErpSection, ErpStack } from '@erp/components/PageKit';
import { StatTile } from '@erp/components/charts/StatParts';
import { KpiRow, LoadFailed } from '@erp/components/HubParts';
import {
  KpiStripSkeleton,
  LoadFailed as InlineLoadFailed,
  SeeAll,
  StatusChip,
} from '@erp/components/CommerceBlocks';
import { employeeListLink, recordLink } from '../../lib/links';
import { num, text } from '../../lib/raw';
import { ENROLLMENT_STATUS, optionOf } from '../../lib/statuses';
import { useEmployeeRecords, useNames } from '../../lib/profileData';
import { dayText } from '../format';
import { ShowingNote } from './ShowingNote';

const ENROLLMENT_FIELDS = [
  'id',
  'course_id',
  'status',
  'enrolled_at',
  'due_date',
  'completed_at',
  'expires_at',
  'score',
];

export function useEnrollments(employeeId: string, enabled: boolean) {
  return useEmployeeRecords(
    'TrainingEnrollment',
    employeeId,
    ENROLLMENT_FIELDS,
    '-enrolled_at',
    enabled,
    50,
  );
}

const isOpen = (r: ErpRecord) => r['status'] === 'assigned' || r['status'] === 'in_progress';
const isLate = (r: ErpRecord, today: string) =>
  isOpen(r) && (isoDayOf(r['due_date']) ?? '9999') < today;

/** The profile's Training tab: completion figures and every enrollment. */
export function TrainingSection({ employeeId }: { readonly employeeId: string }) {
  const navigate = useNavigate();
  const today = localIsoDay();
  const enrollments = useEnrollments(employeeId, true);
  const rows = useMemo(() => enrollments.data?.items ?? [], [enrollments.data]);
  const courses = useNames(
    'TrainingCourse',
    rows.map((r) => text(r['course_id'])),
    true,
  );
  const counts = useMemo(() => {
    const renewed = renewedCompletions(
      rows.filter((r) => r['status'] === 'completed'),
      (r) => text(r['course_id']),
      (r) => isoDayOf(r['completed_at']),
    );
    let overdue = 0;
    let done = 0;
    let live = 0;
    let lapsed = 0;
    let inProgress = 0;
    for (const r of rows) {
      if (isLate(r, today)) overdue += 1;
      if (r['status'] === 'completed') {
        done += 1;
        if ((isoDayOf(r['expires_at']) ?? '9999') < today && !renewed(r)) lapsed += 1;
      }
      if (r['status'] === 'in_progress') inProgress += 1;
      if (r['status'] !== 'cancelled') live += 1;
    }
    return { overdue, done, live, lapsed, inProgress };
  }, [rows, today]);

  return (
    <ErpStack>
      {!enrollments.data && !enrollments.error && <KpiStripSkeleton count={4} />}
      {enrollments.data && (
        <KpiRow label="Training" busy={enrollments.loading}>
          <StatTile
            label="Completed"
            value={`${formatCount(counts.done)} of ${formatCount(counts.live)}`}
            icon={GraduationCapIcon}
            footer={
              counts.live > 0 ? (
                <Meter
                  value={counts.done}
                  max={counts.live}
                  height={4}
                  tone="good"
                  label="Share of training completed"
                />
              ) : undefined
            }
          />
          <StatTile label="In progress" value={formatCount(counts.inProgress)} />
          <StatTile
            label="Overdue"
            value={formatCount(counts.overdue)}
            tone={counts.overdue ? 'bad' : 'neutral'}
          />
          <StatTile
            label="Lapsed"
            value={formatCount(counts.lapsed)}
            hint="Completion expired"
            tone={counts.lapsed ? 'warn' : 'neutral'}
          />
        </KpiRow>
      )}
      <ErpSection
        title="Courses"
        description="Every course this employee is enrolled in, newest first."
        count={enrollments.data ? rows.length : undefined}
        stack="tight"
        actions={
          <SeeAll to={employeeListLink('training', 'enrollments', employeeId, '&status=all')}>
            All enrollments
          </SeeAll>
        }
      >
        {enrollments.error && !enrollments.data ? (
          <LoadFailed
            title="Could not load training."
            error={enrollments.error}
            onRetry={enrollments.reload}
            bare
          />
        ) : (
          <>
            {enrollments.error && (
              <InlineLoadFailed
                quiet
                what="training"
                error={enrollments.error}
                onRetry={enrollments.reload}
                className="m-[var(--erp-panel-pad,0.75rem)] mb-0"
              />
            )}
            <DataTable
              label="Training enrollments"
              rows={rows}
              rowKey={(r, i) => String(r.id ?? i)}
              loading={enrollments.loading && !enrollments.data}
              failed={Boolean(enrollments.error)}
              onRowActivate={(r) => void navigate(recordLink('enrollments', r.id, 'training'))}
              empty={{
                icon: <GraduationCapIcon />,
                title: 'No training assigned',
                hint: 'Enroll the employee in a course from Training.',
              }}
              columns={[
                {
                  key: 'course',
                  header: 'Course',
                  render: (r) =>
                    text(courses.data?.get(text(r['course_id']))?.['name']) || 'Course',
                },
                {
                  key: 'status',
                  header: 'Status',
                  render: (r) => <StatusChip option={optionOf(ENROLLMENT_STATUS, r['status'])} />,
                },
                {
                  key: 'due',
                  header: 'Due',
                  render: (r) => (
                    <span className={isLate(r, today) ? 'font-medium text-bad' : undefined}>
                      {dayText(r['due_date'])}
                    </span>
                  ),
                },
                { key: 'done', header: 'Completed', render: (r) => dayText(r['completed_at']) },
                { key: 'expires', header: 'Expires', render: (r) => dayText(r['expires_at']) },
                {
                  key: 'score',
                  header: 'Score',
                  align: 'right',
                  render: (r) => (r['score'] == null ? '—' : formatQuantity(num(r['score']))),
                },
              ]}
            />
            {enrollments.data && (
              <ShowingNote
                shown={rows.length}
                total={enrollments.data.total}
                one="enrollment"
                className="px-[var(--erp-panel-pad,0.75rem)] pb-2"
              />
            )}
          </>
        )}
      </ErpSection>
    </ErpStack>
  );
}
