import { afterEach, describe, expect, it, vi } from 'vitest';
import { setCompanyTimeZone } from '@erp/kit/days';
import { formFields } from '@erp/kit/entity';

const { callErpFunction } = vi.hoisted(() => ({
  callErpFunction: vi.fn<(name: string, body: Record<string, unknown>) => Promise<unknown>>(),
}));
vi.mock('@erp-platform/api/client', () => ({ callErpFunction }));

import benefits from './module';

const endCoverage = () => {
  const action = benefits.entities
    ?.find((surface) => surface.id === 'enrollments')
    ?.actions?.find((a) => a.id === 'end');
  if (!action) throw new Error('no End coverage action');
  return action;
};

afterEach(() => {
  setCompanyTimeZone(undefined);
  vi.useRealTimers();
  callErpFunction.mockReset();
});

describe('benefits module', () => {
  it('limits the new enrollment picker to active benefit plans', () => {
    const surface = benefits.entities?.find((item) => item.id === 'enrollments');
    expect(surface?.fields.find((field) => field.key === 'benefit_plan_id')?.refFilter).toEqual({
      status: 'active',
    });
  });

  it("ends coverage on the company's today, not the browser's", async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    // 1 Dec, 02:00 UTC is still 30 Nov in New York.
    vi.setSystemTime(new Date('2026-12-01T02:00:00Z'));
    setCompanyTimeZone('America/New_York');
    callErpFunction.mockResolvedValue({});
    await endCoverage().run(
      { id: 'e1', enrollment_date: '2026-01-01', status: 'active' },
      { reason: '' },
    );
    expect(callErpFunction).toHaveBeenCalledWith('terminateBenefitEnrollment', {
      id: 'e1',
      end_date: '2026-11-30',
    });
  });

  it('sets the employee and plan only when enrolling, since the server refuses a change', () => {
    const enrollments = benefits.entities?.find((surface) => surface.id === 'enrollments');
    if (!enrollments) throw new Error('no enrollments surface');
    const keys = (isNew: boolean) => formFields(enrollments, isNew).map((field) => field.key);
    expect(keys(true)).toEqual(expect.arrayContaining(['employee_id', 'benefit_plan_id']));
    expect(keys(false)).not.toContain('employee_id');
    expect(keys(false)).not.toContain('benefit_plan_id');
    expect(keys(false)).toContain('coverage_level');
  });

  it('ends coverage that has not started on its start date', async () => {
    callErpFunction.mockResolvedValue({});
    await endCoverage().run(
      { id: 'e2', enrollment_date: '2999-01-01', status: 'active' },
      { reason: 'Left' },
    );
    expect(callErpFunction).toHaveBeenCalledWith('terminateBenefitEnrollment', {
      id: 'e2',
      end_date: '2999-01-01',
      reason: 'Left',
    });
  });

  it('configures enrollment search fields and archival gates on plans and terminated enrollments', () => {
    const plans = benefits.entities?.find((surface) => surface.id === 'plans');
    const enrollments = benefits.entities?.find((surface) => surface.id === 'enrollments');
    expect(plans?.allowDelete).toBe(true);
    expect(enrollments?.allowDelete).toBe(true);
    expect(enrollments?.deletableIn).toEqual(['terminated']);
    expect(enrollments?.searchFields).toEqual([
      'employee_id',
      'description',
      'termination_reason',
      'status',
    ]);
  });
});
