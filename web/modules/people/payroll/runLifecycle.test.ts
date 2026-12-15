import { describe, expect, it } from 'vitest';
import { payrollRunStatusOption } from './runLifecycle';

describe('payroll run status', () => {
  it('finds a known status and shows an unknown one as itself', () => {
    expect(payrollRunStatusOption('error')).toMatchObject({ label: 'Failed', tone: 'bad' });
    expect(payrollRunStatusOption('queued')).toEqual({ value: 'queued', label: 'queued' });
    expect(payrollRunStatusOption(undefined)).toEqual({ value: '', label: '—' });
  });
});
