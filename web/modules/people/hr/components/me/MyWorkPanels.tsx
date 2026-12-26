import { useMemo, useRef, useState } from 'react';
import {
  CalendarClockIcon,
  ExternalLinkIcon,
  GraduationCapIcon,
  PlayIcon,
  StarIcon,
} from 'lucide-react';
import { Btn, chromeText, cn, EmptyState, focusRing, Skeleton, useToast } from '@linearbits/sdk/ui';
import { dayRangeLabel, localIsoDay } from '@erp/kit/days';
import { formatCount, formatDate, formatQuantity } from '@erp/kit/format';
import { learnCourseHrefFromTrainingCode, learnProgressLabel } from '@erp/kit/learnTraining';
import { navigateToAppUrl } from '@/lib/navigation/appRoute';
import { callErpFunction } from '@erp-platform/api/client';
import { invalidateErpResources, useErpResource } from '@erp-platform/api/useErpResource';
import { ErpSection } from '@erp/components/PageKit';
import { StatusChip } from '@erp/components/CommerceBlocks';
import { LoadFailed } from '@erp/components/HubParts';
import { useFocusRescue } from '@erp/components/focusRescue';
import { hoursText } from '../../lib/attendance';
import { errorText } from '../../lib/errors';
import { shiftHours, trainingAlerts } from '../../lib/selfService';
import { ENROLLMENT_STATUS, optionOf, REVIEW_STATUS } from '../../lib/statuses';
import { dayText } from '../format';
import { TimeOfDay } from '../TimeOfDay';
import { loadMyReviews, loadMyShifts, loadMyTraining } from './loaders';

/** The caller's published shifts for the next two weeks. */
export function MyShiftsPanel() {
  const shifts = useErpResource('hr:my-shifts', loadMyShifts);
  const upcoming = useMemo(() => {
    const now = Date.now();
    return (shifts.data ?? []).filter((s) => Date.parse(s.end) >= now);
  }, [shifts.data]);
  const hours = upcoming.reduce((sum, s) => sum + shiftHours(s), 0);
  return (
    <ErpSection
      padded
      bodyClassName="flex flex-col gap-2"
      title="My shifts"
      description="Your published shifts for the next two weeks."
      count={shifts.data ? upcoming.length : undefined}
      actions={
        upcoming.length > 0 ? (
          <span
            className={cn(chromeText.xs, 'text-ink3')}
          >{`${hoursText(hours)} in two weeks`}</span>
        ) : undefined
      }
    >
      {shifts.error && !shifts.data ? (
        <LoadFailed
          title="Could not load your shifts."
          error={shifts.error}
          onRetry={shifts.reload}
          bare
        />
      ) : !shifts.data ? (
        <Skeleton className="h-20 w-full" />
      ) : upcoming.length === 0 ? (
        <EmptyState
          className="py-4"
          icon={<CalendarClockIcon />}
          title="No shifts in the next two weeks"
          hint="Published shifts on your schedules show up here."
        />
      ) : (
        <ul className="flex flex-col divide-y divide-edge">
          {upcoming.map((s) => (
            <li key={s.id} className="flex items-center gap-2 py-1.5">
              <span className={cn(chromeText.sm, 'w-28 shrink-0 font-medium text-ink')}>
                {formatDate(s.start, { year: false, weekday: 'short' })}
              </span>
              <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate text-ink2 tabular-nums')}>
                <TimeOfDay value={s.start} />–<TimeOfDay value={s.end} />
                {[s.role, s.location].filter(Boolean).length > 0 &&
                  ` · ${[s.role, s.location].filter(Boolean).join(' · ')}`}
              </span>
              <span className={cn(chromeText.xs, 'erp-num text-ink3')}>
                {hoursText(shiftHours(s))}
              </span>
            </li>
          ))}
        </ul>
      )}
    </ErpSection>
  );
}

/** The caller's approved reviews, each acknowledged once read. */
export function MyReviewsPanel() {
  const toast = useToast();
  const [busy, setBusy] = useState<string | null>(null);
  const reviews = useErpResource('hr:my-reviews', loadMyReviews);
  const listRef = useRef<HTMLUListElement>(null);
  useFocusRescue(listRef, { rows: 'li', fallback: listRef });
  const acknowledge = async (id: string) => {
    setBusy(id);
    try {
      await callErpFunction('acknowledgePerformanceReview', { id });
      invalidateErpResources('hr:my-reviews');
      invalidateErpResources('entity:PerformanceReview:');
      toast.push('Review acknowledged', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not acknowledge the review.'), 'error');
    } finally {
      setBusy(null);
    }
  };
  return (
    <ErpSection
      padded
      bodyClassName="flex flex-col gap-2"
      title="My reviews"
      description="Approved reviews of your work; acknowledge each once read."
      count={reviews.data?.length}
    >
      {reviews.error && !reviews.data ? (
        <LoadFailed
          title="Could not load your reviews."
          error={reviews.error}
          onRetry={reviews.reload}
          bare
        />
      ) : !reviews.data ? (
        <Skeleton className="h-16 w-full" />
      ) : reviews.data.length === 0 ? (
        <EmptyState
          className="py-4"
          icon={<StarIcon />}
          title="No reviews yet"
          hint="Approved reviews of your work show here."
        />
      ) : (
        <ul
          ref={listRef}
          tabIndex={-1}
          aria-label="Your reviews"
          className="flex flex-col divide-y divide-edge outline-none"
        >
          {reviews.data.map((r) => (
            <li key={r.id} className="flex flex-col gap-1 py-2">
              <div className="flex items-center gap-2">
                <span className={cn(chromeText.sm, 'min-w-0 flex-1 truncate font-medium text-ink')}>
                  {r.name || dayRangeLabel(r.start, r.end) || 'Review'}
                </span>
                {r.score !== null && (
                  <span className={cn(chromeText.sm, 'erp-num font-semibold text-[var(--eh-ink)]')}>
                    {`${formatQuantity(r.score)} / 5`}
                  </span>
                )}
                <StatusChip option={optionOf(REVIEW_STATUS, r.status)} />
              </div>
              <p className={cn(chromeText.xs, 'text-ink3')}>
                {[dayRangeLabel(r.start, r.end), r.reviewer && `by ${r.reviewer}`]
                  .filter(Boolean)
                  .join(' · ')}
              </p>
              {r.summary && (
                <p className={cn(chromeText.xs, 'line-clamp-3 text-ink2')}>{r.summary}</p>
              )}
              {r.status === 'approved' && (
                <Btn
                  size="xs"
                  variant="primary"
                  className="self-start"
                  disabled={busy !== null && busy !== r.id}
                  loading={busy === r.id}
                  onClick={() => void acknowledge(r.id)}
                >
                  I have read it
                </Btn>
              )}
            </li>
          ))}
        </ul>
      )}
    </ErpSection>
  );
}

/** The caller's courses: due dates, renewals, and a way into each. */
export function MyTrainingPanel() {
  const toast = useToast();
  const [busy, setBusy] = useState<string | null>(null);
  const training = useErpResource('hr:my-training', loadMyTraining);
  const listRef = useRef<HTMLUListElement>(null);
  useFocusRescue(listRef, { rows: 'li', fallback: listRef });
  const start = async (id: string) => {
    setBusy(id);
    try {
      await callErpFunction('startMyTrainingEnrollment', { id });
      invalidateErpResources('hr:my-training');
      invalidateErpResources('entity:TrainingEnrollment:');
      toast.push('Course started', 'success');
    } catch (err) {
      toast.push(errorText(err, 'Could not start the course.'), 'error');
    } finally {
      setBusy(null);
    }
  };
  const data = training.data;
  const today = data?.today || localIsoDay();
  const alerts = data ? trainingAlerts(data.enrollments, today) : { overdue: 0, expiring: 0 };
  return (
    <ErpSection
      padded
      bodyClassName="flex flex-col gap-2"
      title="My training"
      description="Courses assigned to you, with due and renewal dates."
      count={data?.enrollments.length}
      actions={
        alerts.overdue + alerts.expiring > 0 ? (
          <span className={cn(chromeText.xs, 'font-medium text-warn')}>
            {[
              alerts.overdue && `${formatCount(alerts.overdue)} overdue`,
              alerts.expiring && `${formatCount(alerts.expiring)} expiring soon`,
            ]
              .filter(Boolean)
              .join(' · ')}
          </span>
        ) : undefined
      }
    >
      {training.error && !data ? (
        <LoadFailed
          title="Could not load your training."
          error={training.error}
          onRetry={training.reload}
          bare
        />
      ) : !data ? (
        <Skeleton className="h-16 w-full" />
      ) : data.enrollments.length === 0 ? (
        <EmptyState
          className="py-4"
          icon={<GraduationCapIcon />}
          title="No courses assigned"
          hint="Courses HR assigns to you show up here."
        />
      ) : (
        <ul
          ref={listRef}
          tabIndex={-1}
          aria-label="Your courses"
          className="flex flex-col divide-y divide-edge outline-none"
        >
          {data.enrollments.map((e) => {
            const late =
              (e.status === 'assigned' || e.status === 'in_progress') && e.due && e.due < today;
            const learnHref = learnCourseHrefFromTrainingCode(e.code);
            return (
              <li key={e.id} className="flex items-center gap-2 py-1.5">
                <span className="min-w-0 flex-1">
                  <span className={cn(chromeText.sm, 'block truncate text-ink')}>
                    {learnHref ? e.course : e.code ? `${e.course} · ${e.code}` : e.course}
                  </span>
                  {learnHref && (
                    <span className={cn(chromeText.xs, 'block truncate text-ink3')}>
                      {`Linear Learn course · ${learnProgressLabel(e.status)}`}
                    </span>
                  )}
                  <span
                    className={cn(
                      chromeText.xs,
                      'block truncate',
                      late ? 'font-medium text-bad' : 'text-ink3',
                    )}
                  >
                    {e.status === 'completed'
                      ? `Completed ${dayText(e.completed)}${e.expires ? ` · renew by ${dayText(e.expires)}` : ''}${e.score !== null ? ` · score ${formatQuantity(e.score)}` : ''}`
                      : e.due
                        ? `Due ${dayText(e.due)}`
                        : 'No due date'}
                  </span>
                </span>
                <StatusChip option={optionOf(ENROLLMENT_STATUS, e.status)} />
                {learnHref && e.status !== 'cancelled' && (
                  <a
                    href={learnHref}
                    onClick={(event) => {
                      if (
                        !event.metaKey &&
                        !event.ctrlKey &&
                        !event.shiftKey &&
                        !event.altKey &&
                        event.button === 0
                      ) {
                        event.preventDefault();
                        navigateToAppUrl(learnHref);
                      }
                    }}
                    className={cn(
                      chromeText.xs,
                      focusRing,
                      'inline-flex shrink-0 items-center gap-1 font-semibold text-[var(--eh-ink)] hover:underline',
                    )}
                  >
                    {e.status === 'completed' ? 'Open in Linear Learn' : 'Continue in Linear Learn'}
                    <ExternalLinkIcon aria-hidden="true" className="size-3 rtl:-scale-x-100" />
                  </a>
                )}
                {e.canStart && !learnHref && (
                  <Btn
                    size="xs"
                    variant="primary"
                    icon={<PlayIcon className="size-3" />}
                    disabled={busy !== null && busy !== e.id}
                    loading={busy === e.id}
                    onClick={() => void start(e.id)}
                  >
                    Start
                  </Btn>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </ErpSection>
  );
}
