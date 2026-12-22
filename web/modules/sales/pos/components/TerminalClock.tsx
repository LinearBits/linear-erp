import { LogInIcon, LogOutIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { formatTime } from '@erp/kit/format';
import type { ClockAction, StaffClock } from '../lib/terminalAuth';

/** "Karim clocked out at 17:05, after 8 h 3 min." */
export function clockedText(name: string, action: ClockAction, clock: StaffClock): string {
  if (action === 'in' || !clock.clockOut)
    return `${name} clocked in at ${formatTime(clock.clockIn)}.`;
  const minutes = Math.round((Date.parse(clock.clockOut) - Date.parse(clock.clockIn)) / 60_000);
  const worked = [
    minutes >= 60 ? `${Math.floor(minutes / 60)} h` : '',
    minutes % 60 > 0 || minutes < 60 ? `${minutes % 60} min` : '',
  ].filter(Boolean);
  return `${name} clocked out at ${formatTime(clock.clockOut)}, after ${worked.join(' ')}.`;
}

/** Clocking in and out under the PIN pad: the same person and PIN, and the till stays locked. */
export function TerminalClock({
  offline,
  ready,
  clocked,
  onClock,
}: {
  readonly offline: boolean;
  /** A person and a PIN are entered. */
  readonly ready: boolean;
  /** What the last clock recorded. */
  readonly clocked: string | null;
  readonly onClock: (action: ClockAction) => void;
}) {
  const blocked = offline || !ready;
  return (
    <div
      role="group"
      aria-label="Working hours"
      className="space-y-2 border-t border-border-default pt-2.5"
    >
      <div className="grid grid-cols-2 gap-1.5">
        <Btn
          variant="quiet"
          className="min-h-11 justify-center"
          icon={<LogInIcon className="size-4" />}
          disabled={blocked}
          onClick={() => onClock('in')}
        >
          Clock in
        </Btn>
        <Btn
          variant="quiet"
          className="min-h-11 justify-center"
          icon={<LogOutIcon className="size-4" />}
          disabled={blocked}
          onClick={() => onClock('out')}
        >
          Clock out
        </Btn>
      </div>
      <p role="status" className={cn(chromeText.xs, 'm-0', clocked ? 'text-good' : 'text-ink3')}>
        {clocked ??
          (offline
            ? 'Clocking in and out needs a connection.'
            : 'Enter your PIN, then clock in or out. The till stays locked.')}
      </p>
    </div>
  );
}
