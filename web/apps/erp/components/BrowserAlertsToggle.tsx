import { useState } from 'react';
import { BellIcon } from 'lucide-react';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import type { BrowserAlerts } from '@erp/kit/browserAlerts';

/**
 * Turns this browser's notifications on or off. It shows nothing where the
 * browser has none, and asks for permission only when its button is pressed.
 */
export function BrowserAlertsToggle({
  alerts,
  offLabel,
  onText,
  className,
}: {
  readonly alerts: BrowserAlerts;
  /** The button that turns them on, e.g. "Tell me when it's ready". */
  readonly offLabel: string;
  /** What happens while they are on. */
  readonly onText: string;
  readonly className?: string;
}) {
  const [asked, setAsked] = useState(false);
  if (alerts.state === 'unsupported') return null;
  if (alerts.state === 'blocked')
    return asked ? (
      <p role="status" className={cn(chromeText.sm, 'm-0 text-ink3', className)}>
        Your browser blocks notifications from this site. Allow them in the browser’s site settings,
        then try again.
      </p>
    ) : null;
  if (alerts.state === 'on')
    return (
      <p
        role="status"
        className={cn(chromeText.sm, 'm-0 flex flex-wrap items-center gap-2 text-ink2', className)}
      >
        <span>{onText}</span>
        <Btn size="sm" variant="ghost" onClick={alerts.turnOff}>
          Turn off
        </Btn>
      </p>
    );
  return (
    <Btn
      size="sm"
      className={cn('w-fit', className)}
      onClick={() => {
        setAsked(true);
        alerts.turnOn();
      }}
    >
      <BellIcon aria-hidden="true" className="size-4" />
      {offLabel}
    </Btn>
  );
}
