import { describe, expect, it } from 'vitest';
import timesheets from './module';

describe('timesheets module', () => {
  it('offers deleting a draft timesheet only: a sent-back one is fixed and resubmitted', () => {
    const surface = timesheets.entities?.find((s) => s.id === 'timesheets');
    expect(surface?.deletableIn).toEqual(['draft']);
  });
});
