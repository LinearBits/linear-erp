// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { AuditPanel, NextRunsPanel } from './CronPanels';
import type { Check } from './cron';
import { useCronExports } from './useCronExports';
import { useSchedule } from './useSchedule';

const pass = (id: string): Check => ({ id, level: 'pass', title: id, body: '' });
const warn: Check = { id: 'rate', level: 'warn', title: 'Fires often', body: 'Every minute.' };

describe('AuditPanel', () => {
  afterEach(cleanup);

  it('counts every check when all of them pass', () => {
    render(<AuditPanel checks={[pass('a'), pass('b')]} onShowEvidence={() => undefined} />);
    expect(screen.getByText('All 2 checks pass.')).toBeTruthy();
  });

  it('words the passing remainder for one check and for several', () => {
    const { rerender } = render(
      <AuditPanel checks={[warn, pass('a')]} onShowEvidence={() => undefined} />,
    );
    expect(screen.getByText('Fires often')).toBeTruthy();
    expect(screen.getByText('The other check passes.')).toBeTruthy();

    rerender(<AuditPanel checks={[warn, pass('a'), pass('b')]} onShowEvidence={() => undefined} />);
    expect(screen.getByText('All 2 other checks pass.')).toBeTruthy();
  });
});

const NOW = new Date('2026-11-30T12:00:00Z');
const EXPRESSION = '5 0,14 * * *';

function Runs({ zone, copy }: { readonly zone: string; readonly copy: (text: string) => void }) {
  const schedule = useSchedule({
    expression: EXPRESSION,
    target: 'unix',
    tz: zone,
    zone,
    systemTz: zone,
    now: NOW,
  });
  const exports = useCronExports({
    schedule,
    expression: EXPRESSION,
    command: 'backup.sh',
    target: 'unix',
    tz: zone,
    zone,
    copy,
    showToast: () => undefined,
  });
  return (
    <>
      <NextRunsPanel
        schedule={schedule}
        now={NOW}
        zone={zone}
        showAll={false}
        onShowAll={() => undefined}
      />
      <button tabIndex={0} type="button" onClick={exports.copyRunsList}>
        Copy runs
      </button>
    </>
  );
}

const shownRuns = () =>
  Array.from(document.querySelectorAll('.ledger-abs'), (run) => run.textContent);

describe('NextRunsPanel', () => {
  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it('copies a single run as an unambiguous UTC timestamp from a different zone', () => {
    const write = vi.spyOn(navigator.clipboard, 'writeText').mockResolvedValue(undefined);
    render(<Runs zone="Asia/Tokyo" copy={() => undefined} />);
    fireEvent.click(screen.getByRole('button', { name: 'Copy run 1 as UTC ISO timestamp' }));
    expect(write).toHaveBeenCalledWith('2026-11-30T15:05:00.000Z');
  });

  it('shows each run on a 24-hour clock in the schedule zone, and copies the same lines', () => {
    const copy = vi.fn();
    render(<Runs zone="UTC" copy={copy} />);
    expect(shownRuns().slice(0, 3)).toEqual([
      'Mon, Nov 30 · 14:05',
      'Tue, Dec 1 · 00:05',
      'Tue, Dec 1 · 14:05',
    ]);

    fireEvent.click(screen.getByRole('button', { name: 'Copy runs' }));
    const [text] = copy.mock.calls[0] ?? [];
    expect(String(text).split('\n').slice(1, 4)).toEqual(shownRuns().slice(0, 3));
  });

  it('compares UTC alongside scheduled local times and hides it again', () => {
    render(<Runs zone="Asia/Tokyo" copy={() => undefined} />);
    const button = screen.getByRole('button', { name: 'Compare UTC' });
    fireEvent.click(button);
    expect(shownRuns()[0]).toContain('Tue, Dec 1 · 00:05Mon, Nov 30 · 15:05 UTC');
    fireEvent.click(button);
    expect(shownRuns()[0]).toBe('Tue, Dec 1 · 00:05');
  });

  it('reads the runs in a zone other than the viewer one', () => {
    render(<Runs zone="Asia/Tokyo" copy={() => undefined} />);
    expect(shownRuns().slice(0, 2)).toEqual(['Tue, Dec 1 · 00:05', 'Tue, Dec 1 · 14:05']);
  });

  // New York springs forward on Sunday, March 14 2027, skipping 02:00–02:59.
  function DstLedger({ expression }: { readonly expression: string }) {
    const zone = 'America/New_York';
    const schedule = useSchedule({
      expression,
      target: 'unix',
      tz: zone,
      zone,
      systemTz: zone,
      now: NOW,
    });
    return (
      <NextRunsPanel
        schedule={schedule}
        now={NOW}
        zone={zone}
        showAll={false}
        onShowAll={() => undefined}
      />
    );
  }

  it('shows a run lost to spring-forward when the schedule runs that day', () => {
    render(<DstLedger expression="30 2 * * 0" />);
    expect(screen.queryByText('skipped')).toBeTruthy();
  });

  it('explains startup schedules without reporting an invalid expression', () => {
    render(<DstLedger expression="@reboot" />);
    expect(screen.getByText(/Runs on startup/)).toBeTruthy();
    expect(screen.queryByText(/Fix the expression/)).toBeNull();
  });

  it('shows no lost run when the schedule does not run on the spring-forward day', () => {
    render(<DstLedger expression="30 2 * * 1-5" />);
    expect(screen.queryByText('skipped')).toBeNull();
  });
});
