import { pagePath } from '@/lib/navigation/appRoute';

/**
 * Linear Learn courses in ERP Training: a training course imported from Learn
 * has `course_code = "LEARN:<courseId>"`, and its assigned enrollments move
 * with the employee's Learn progress (`backend/internal/domains/enterprise/erpbridge`).
 */
const LEARN_TRAINING_CODE_PREFIX = 'LEARN:';

export function learnTrainingCode(learnCourseId: string): string {
  return `${LEARN_TRAINING_CODE_PREFIX}${learnCourseId.trim()}`;
}

export function learnCourseIdFromTrainingCode(courseCode: string): string | null {
  const trimmed = courseCode.trim();
  if (!trimmed.toUpperCase().startsWith(LEARN_TRAINING_CODE_PREFIX)) return null;
  const id = trimmed.slice(LEARN_TRAINING_CODE_PREFIX.length).trim();
  return id || null;
}

/** The Learn course map, `/learn/map/<courseId>`. */
export function learnCourseHref(learnCourseId: string): string {
  return `${pagePath('course')}/${encodeURIComponent(learnCourseId)}`;
}

export function learnCourseHrefFromTrainingCode(courseCode: string): string | null {
  const id = learnCourseIdFromTrainingCode(courseCode);
  return id ? learnCourseHref(id) : null;
}

/** How an enrollment's Linear Learn progress reads: "Not started in Linear Learn", … */
export function learnProgressLabel(status: string): string {
  switch (status) {
    case 'in_progress':
      return 'In progress in Linear Learn';
    case 'completed':
      return 'Completed in Linear Learn';
    case 'cancelled':
      return 'Cancelled';
    default:
      return 'Not started in Linear Learn';
  }
}
