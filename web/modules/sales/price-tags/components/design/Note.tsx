import type { ReactNode } from 'react';
import { AlertCircleIcon, AlertTriangleIcon, CircleCheckIcon, XIcon } from 'lucide-react';
import { tooltipProps } from '../app/useTooltip';
import type { JSX } from 'react';

export type NoteTone = 'success' | 'warning' | 'error';

const NOTE_ICONS = {
  success: CircleCheckIcon,
  warning: AlertTriangleIcon,
  error: AlertCircleIcon,
} as const;

export function Note({
  tone,
  children,
  action,
  onDismiss,
}: {
  tone: NoteTone;
  children: ReactNode;
  action?: ReactNode | undefined;
  onDismiss?: (() => void) | undefined;
}): JSX.Element {
  const Icon = NOTE_ICONS[tone];
  return (
    <div className={`lp-note lp-note--${tone}`} role={tone === 'error' ? 'alert' : 'status'}>
      <Icon className="lp-note__icon" size={14} aria-hidden="true" />
      <div className="lp-note__body">
        <span>{children}</span>
        {action}
      </div>
      {onDismiss ? (
        <button
          type="button"
          className="lp-note__dismiss"
          aria-label="Dismiss message"
          tabIndex={0}
          {...tooltipProps('Dismiss')}
          onClick={onDismiss}
        >
          <XIcon size={12} />
        </button>
      ) : null}
    </div>
  );
}
