import { describe, expect, it } from 'vitest';
import {
  completionRate,
  courseCards,
  courseMeta,
  enrollmentStatusLabel,
  hoursText,
  isExpired,
  isExpiring,
  isOverdue,
  learnEnrollments,
  matchesCourse,
  percent,
  sortCourseCards,
  summarizeTraining,
  toCourse,
  toEnrollment,
  type Course,
  type Enrollment,
} from './trainingHub';

const TODAY = '2026-11-28';

function course(id: string, extra: Partial<Course> = {}): Course {
  return {
    id,
    code: id.toUpperCase(),
    name: id,
    type: 'skills',
    hours: null,
    renewalMonths: null,
    ownerId: '',
    status: 'active',
    ...extra,
  };
}

function enrollment(id: string, extra: Partial<Enrollment> = {}): Enrollment {
  return {
    id,
    courseId: 'c1',
    employeeId: 'e1',
    status: 'assigned',
    due: null,
    expires: null,
    completed: null,
    ...extra,
  };
}

describe('training hub', () => {
  it('reads courses and enrollments, skipping unknown statuses', () => {
    expect(toCourse({ id: 'c', name: 'Safety', duration_hours: '2.5', renewal_months: 0 })).toEqual(
      {
        id: 'c',
        code: '',
        name: 'Safety',
        type: '',
        hours: 2.5,
        renewalMonths: null,
        ownerId: '',
        status: 'draft',
      },
    );
    expect(
      toEnrollment({ id: 'e', status: 'completed', expires_at: '2027-01-01T00:00:00Z' }),
    ).toMatchObject({ status: 'completed', expires: '2027-01-01' });
    expect(toEnrollment({ id: 'e', status: 'archived' })).toBeNull();
  });

  it('flags overdue, expiring, and expired enrollments', () => {
    expect(isOverdue(enrollment('a', { due: '2026-11-01' }), TODAY)).toBe(true);
    expect(isOverdue(enrollment('a', { due: '2026-11-01', status: 'completed' }), TODAY)).toBe(
      false,
    );
    expect(isOverdue(enrollment('a', { due: TODAY }), TODAY)).toBe(false);
    const done = (expires: string) => enrollment('d', { status: 'completed', expires });
    expect(isExpiring(done('2026-12-20'), TODAY)).toBe(true);
    expect(isExpiring(done('2027-02-01'), TODAY)).toBe(false);
    expect(isExpired(done('2026-11-27'), TODAY)).toBe(true);
    expect(isExpiring(done('2026-11-27'), TODAY)).toBe(false);
  });

  it('builds course cards for active courses with counts and completion', () => {
    const cards = courseCards(
      [course('c1'), course('c2'), course('old', { status: 'retired' })],
      [
        enrollment('1', { status: 'completed' }),
        enrollment('2', { status: 'in_progress' }),
        enrollment('3', { status: 'cancelled' }),
        enrollment('4', { due: '2026-11-01' }),
        enrollment('5', { courseId: 'old', status: 'completed' }),
      ],
      TODAY,
    );
    expect(cards.map((c) => c.course.id)).toEqual(['c1', 'c2']);
    expect(cards[0]).toMatchObject({
      counts: { assigned: 1, in_progress: 1, completed: 1, cancelled: 1 },
      enrolled: 3,
      overdue: 1,
    });
    expect(cards[0]!.completion).toBeCloseTo(1 / 3);
    expect(cards[1]).toMatchObject({ enrolled: 0, completion: null });
  });

  it('summarizes enrollments with sorted attention lists', () => {
    const summary = summarizeTraining(
      [
        enrollment('late2', { due: '2026-11-20' }),
        enrollment('late1', { due: '2026-10-01', status: 'in_progress' }),
        enrollment('exp', { status: 'completed', expires: '2026-12-01' }),
        enrollment('gone', { status: 'completed', expires: '2026-01-01' }),
        enrollment('x', { status: 'cancelled', due: '2026-01-01' }),
      ],
      TODAY,
    );
    expect(summary.overdue.map((e) => e.id)).toEqual(['late1', 'late2']);
    expect(summary.expiring.map((e) => e.id)).toEqual(['exp']);
    expect(summary.expired).toBe(1);
    expect(summary.expiredRows.map((e) => e.id)).toEqual(['gone']);
    expect(summary.enrolled).toBe(4);
    expect(summary.completion).toBeCloseTo(0.5);
    expect(completionRate({ assigned: 0, in_progress: 0, completed: 0, cancelled: 2 })).toBeNull();
  });
});

describe('summarizeTraining renewals', () => {
  const done = (id: string, completed: string, expires: string, extra: Partial<Enrollment> = {}) =>
    enrollment(id, { status: 'completed', completed, expires, ...extra });

  it('leaves out a completion that a later one of the same course replaced', () => {
    const summary = summarizeTraining(
      [
        done('expired', '2025-01-10', '2026-01-10'),
        done('expiring', '2025-12-05', '2026-12-05'),
        done('current', '2026-11-20', '2027-11-20'),
      ],
      TODAY,
    );
    expect(summary.expiring).toEqual([]);
    expect(summary.expired).toBe(0);
    expect(summary.expiredRows).toEqual([]);
    expect(summary.counts.completed).toBe(3);
  });

  it('keeps one that was only assigned again, or renewed for another person or course', () => {
    const summary = summarizeTraining(
      [
        done('expired', '2025-01-10', '2026-01-10'),
        enrollment('again', { status: 'in_progress' }),
        done('peer', '2026-11-20', '2027-11-20', { employeeId: 'e2' }),
        done('other', '2026-11-20', '2027-11-20', { courseId: 'c2' }),
      ],
      TODAY,
    );
    expect(summary.expired).toBe(1);
  });
});

describe('learnEnrollments', () => {
  it('lists the open and completed enrollments of LEARN courses, in progress first', () => {
    const courses = [
      course('go', { code: 'LEARN:go', name: 'Go' }),
      course('sql', { code: 'LEARN:sql', name: 'SQL' }),
      course('fire', { code: 'FIRE-101', name: 'Fire safety' }),
    ];
    const enroll = (id: string, courseId: string, status: Enrollment['status']): Enrollment => ({
      id,
      courseId,
      employeeId: 'e1',
      status,
      due: null,
      expires: null,
      completed: null,
    });
    const rows = learnEnrollments(
      courses,
      [
        enroll('1', 'go', 'completed'),
        enroll('2', 'sql', 'in_progress'),
        enroll('3', 'fire', 'assigned'),
        enroll('4', 'go', 'cancelled'),
        enroll('5', 'go', 'assigned'),
      ],
      (code) => (code.startsWith('LEARN:') ? code.slice(6) : null),
    );
    expect(rows.map((r) => [r.enrollment.id, r.learnCourseId])).toEqual([
      ['2', 'sql'],
      ['5', 'go'],
      ['1', 'go'],
    ]);
  });
});

describe('training labels', () => {
  it('describes a course in one line', () => {
    expect(courseMeta(course('onb', { type: 'onboarding', hours: 4, renewalMonths: 12 }))).toBe(
      'ONB · Onboarding · 4 h · renew every 12 mo',
    );
    expect(courseMeta(course('x', { code: '', type: '' }))).toBe('no renewal');
  });

  it('matches a course by name, code or type', () => {
    const c = course('fire', { name: 'Fire safety', code: 'SAF-1', type: 'safety' });
    expect(matchesCourse(c, '')).toBe(true);
    expect(matchesCourse(c, ' FIRE ')).toBe(true);
    expect(matchesCourse(c, 'saf-1')).toBe(true);
    expect(matchesCourse(c, 'Safety')).toBe(true);
    expect(matchesCourse(c, 'leadership')).toBe(false);
  });

  it('formats shares and enrollment statuses', () => {
    expect(percent(null)).toBe('—');
    expect(percent(0.426)).toBe('43%');
    expect(hoursText(1.5)).toBe('1.5 h');
    expect(hoursText(4)).toBe('4 h');
    expect(enrollmentStatusLabel('in_progress')).toBe('In progress');
  });

  it('sorts the catalog by a column, keeping the busiest-first order on ties', () => {
    const cards = courseCards(
      [
        course('a', { name: 'Fire safety', type: 'safety', hours: 2 }),
        course('b', { name: 'Budgeting', type: 'leadership', renewalMonths: 12 }),
        course('c', { name: 'Coding', type: 'skills', hours: 6 }),
      ],
      [
        enrollment('1', { courseId: 'c', status: 'completed' }),
        enrollment('2', { courseId: 'c', status: 'assigned' }),
        enrollment('3', { courseId: 'a', status: 'assigned', due: '2026-11-01' }),
      ],
      TODAY,
    );
    const ids = (sort: Parameters<typeof sortCourseCards>[1]) =>
      sortCourseCards(cards, sort).map((card) => card.course.id);
    expect(ids('-enrolled')).toEqual(['c', 'a', 'b']);
    expect(ids('course')).toEqual(['b', 'c', 'a']);
    expect(ids('-type')).toEqual(['c', 'a', 'b']);
    expect(ids('hours')).toEqual(['a', 'c', 'b']);
    expect(ids('-hours')).toEqual(['c', 'a', 'b']);
    expect(ids('renewal')).toEqual(['b', 'c', 'a']);
    expect(ids('-completion')).toEqual(['c', 'a', 'b']);
    expect(ids('-overdue')).toEqual(['a', 'c', 'b']);
    expect(cards.map((card) => card.course.id)).toEqual(['c', 'a', 'b']);
  });
});
