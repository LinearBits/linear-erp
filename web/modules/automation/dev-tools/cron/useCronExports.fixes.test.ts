// @vitest-environment happy-dom
import { renderHook } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { Schedule } from './useSchedule';
import { useCronExports } from './useCronExports';

const baseSchedule: Schedule = {
  valid: true,
  stale: false,
  effective: '0 9 * * *',
  parsed: { kind: 'macro', macro: '@daily', expanded: '0 9 * * *' },
  meaning: 'At 09:00',
  shown: { meaning: 'At 09:00', counts: {} },
  lints: [],
  checks: [],
  runs: [new Date('2026-06-01T09:00:00Z')],
  errorFields: new Set(),
  grid: [],
};

describe('useCronExports timezone parity', () => {
  it('allows CRON_TZ crontab line, unix, k8s, and runs copy in non-UTC zones while gating UTC-only targets', () => {
    const copy = vi.fn();
    const showToast = vi.fn();

    const k8s = renderHook(() =>
      useCronExports({
        schedule: baseSchedule,
        expression: '0 9 * * *',
        command: '/bin/run',
        target: 'k8s',
        tz: 'America/New_York',
        zone: 'America/New_York',
        copy,
        showToast,
      }),
    );
    expect(k8s.result.current.deployTzMismatch).toBe(false);
    k8s.result.current.copyCrontabLine();
    k8s.result.current.copyPlatformSnippet();
    k8s.result.current.copyRunsList();
    expect(copy).toHaveBeenCalledTimes(3);
    expect(String(copy.mock.calls[0]?.[0])).toContain('CRON_TZ=America/New_York');
    expect(String(copy.mock.calls[1]?.[0])).toContain('timeZone: "America/New_York"');

    copy.mockClear();
    const gha = renderHook(() =>
      useCronExports({
        schedule: baseSchedule,
        expression: '0 9 * * *',
        command: '/bin/run',
        target: 'gha',
        tz: 'America/New_York',
        zone: 'America/New_York',
        copy,
        showToast,
      }),
    );
    expect(gha.result.current.deployTzMismatch).toBe(true);
    gha.result.current.copyCrontabLine();
    expect(copy).toHaveBeenCalledTimes(1);
    gha.result.current.copyPlatformSnippet();
    expect(copy).toHaveBeenCalledTimes(1);
    expect(showToast).toHaveBeenCalledWith(expect.stringContaining('America/New_York'));
  });
});
