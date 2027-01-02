import { describe, expect, it, vi } from 'vitest';
import { formFields, isFieldEditable } from '@erp/kit/entity';

vi.mock('@erp-platform/api/client', () => ({ callErpFunction: vi.fn() }));

import training from './module';

const enrollments = () => {
  const surface = training.entities?.find((s) => s.id === 'enrollments');
  if (!surface) throw new Error('no enrollments surface');
  return surface;
};

describe('training module', () => {
  it('sets the employee and course only when enrolling, and restricts course picker to active courses', () => {
    const keys = (isNew: boolean) => formFields(enrollments(), isNew).map((field) => field.key);
    expect(keys(true)).toEqual(expect.arrayContaining(['employee_id', 'course_id']));
    expect(keys(false)).not.toContain('employee_id');
    expect(keys(false)).not.toContain('course_id');
    const courseField = formFields(enrollments(), true).find((field) => field.key === 'course_id');
    expect(courseField?.refFilter).toEqual({ status: 'active' });
  });

  it('edits an enrollment only while it is open: the server refuses a completed or cancelled one', () => {
    const surface = enrollments();
    for (const field of formFields(surface, false)) {
      expect(isFieldEditable(surface, field, { id: 'e1', status: 'in_progress' })).toBe(true);
      expect(isFieldEditable(surface, field, { id: 'e1', status: 'completed' })).toBe(false);
      expect(isFieldEditable(surface, field, { id: 'e1', status: 'cancelled' })).toBe(false);
    }
  });
});
