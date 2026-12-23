/**
 * @vitest-environment happy-dom
 */
import { useState } from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { planCovers } from '@erp/kit/planLimits';
import { PlanLimitFields } from './PlanLimitFields';

function Editor() {
  const [plan, setPlan] = useState<Parameters<typeof PlanLimitFields>[0]['plan']>({
    people_limit: 5,
  });
  return (
    <>
      <PlanLimitFields plan={plan} onChange={(limits) => setPlan({ ...plan, ...limits })} />
      <output>{JSON.stringify(plan)}</output>
    </>
  );
}

describe('plan limits', () => {
  it('reads a missing limit as none, and an emptied field takes the limit off', () => {
    render(<Editor />);
    const people = screen.getByLabelText<HTMLInputElement>('People covered');
    const tills = screen.getByLabelText<HTMLInputElement>('Tills covered');
    expect(people.value).toBe('5');
    expect(tills.value).toBe('');
    expect(tills.placeholder).toBe('No limit');

    fireEvent.change(tills, { target: { value: '3' } });
    fireEvent.change(people, { target: { value: '' } });
    expect(JSON.parse(screen.getByRole('status').textContent ?? '')).toEqual({
      people_limit: null,
      till_limit: 3,
    });
  });

  it('says what a plan covers, and nothing for a plan without limits', () => {
    expect(planCovers({ people: 1, companies: 2, tills: null })).toBe('1 person · 2 companies');
    expect(planCovers({ people: null, companies: null, tills: null })).toBe('');
  });
});
