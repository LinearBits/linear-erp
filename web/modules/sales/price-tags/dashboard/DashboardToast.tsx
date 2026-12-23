import { useRef } from 'react';
import { CheckCircle2Icon, CircleAlertIcon, XIcon } from 'lucide-react';
import { tooltipProps } from '../components/app/useTooltip';
import { restoreFocus } from '../hooks/useModalDialog';
import type { DashboardToast, ToastTone } from './cardActions';

/** Failures stay up long enough to read, as they do in the studio. */
const TOAST_MS: Record<ToastTone, number> = { success: 3200, error: 7000 };

export type ShownToast = DashboardToast & { key: number };

/** How long the toast stays up: not at all without one, and not timed while it holds focus. */
export function toastTimeout(toast: ShownToast | null, held: boolean): number | null {
  return toast && !held ? TOAST_MS[toast.tone] : null;
}

interface ToastProps {
  onDismiss(): void;
  /** True while focus is inside the toast, which keeps it up. */
  onHoldChange(held: boolean): void;
}

/**
 * One toast. It never takes focus when it appears; a keyboard user who moves
 * into it holds it up, and Dismiss puts them back where they came from.
 */
export function DashboardToastCard({
  toast,
  onDismiss,
  onHoldChange,
}: ToastProps & { toast: ShownToast }) {
  const cameFrom = useRef<HTMLElement | null>(null);
  const ToastIcon = toast.tone === 'error' ? CircleAlertIcon : CheckCircle2Icon;
  return (
    <div
      className="dash-toast"
      data-tone={toast.tone}
      onFocus={(event) => {
        const from = event.relatedTarget;
        if (event.currentTarget.contains(from)) return;
        // Coming back to the window has no origin; keep the last one.
        if (from) cameFrom.current = from as HTMLElement;
        onHoldChange(true);
      }}
      onBlur={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget)) {
          onHoldChange(false);
        }
      }}
    >
      <ToastIcon size={16} strokeWidth={2.2} aria-hidden="true" />
      <span className="dash-toast__text">{toast.message}</span>
      {toast.tone === 'error' ? (
        <button
          type="button"
          className="dash-toast__close"
          aria-label="Dismiss message"
          tabIndex={0}
          {...tooltipProps('Dismiss')}
          onClick={() => {
            const back = cameFrom.current;
            cameFrom.current = null;
            if (back?.isConnected) restoreFocus(back);
            onDismiss();
          }}
        >
          <XIcon size={14} aria-hidden="true" />
        </button>
      ) : null}
    </div>
  );
}

/** Success in a polite status slot, errors in an alert slot, as in the studio. */
export function DashboardToastRegion({
  toast,
  ...props
}: ToastProps & { toast: ShownToast | null }) {
  const card = toast ? <DashboardToastCard key={toast.key} toast={toast} {...props} /> : null;
  return (
    <div className="dash-toast-region">
      <div role="status" aria-live="polite">
        {toast?.tone === 'success' ? card : null}
      </div>
      <div role="alert">{toast?.tone === 'error' ? card : null}</div>
    </div>
  );
}
