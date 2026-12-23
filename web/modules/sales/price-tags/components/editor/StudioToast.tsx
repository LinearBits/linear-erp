import { useEffect, useState } from 'react';
import { CheckCircle2Icon, CircleAlertIcon, Loader2Icon, XIcon } from 'lucide-react';
import {
  STUDIO_TOAST_MS,
  dismissStudioToast,
  getStudioToast,
  subscribeStudioToast,
  type StudioToast,
} from './studioToastStore';
import { tooltipProps } from '../app/useTooltip';
import type { JSX } from 'react';

const ICONS = {
  working: Loader2Icon,
  success: CheckCircle2Icon,
  error: CircleAlertIcon,
} as const;

export function StudioToastHost(): JSX.Element {
  const [toast, setToast] = useState<StudioToast | null>(() => getStudioToast());

  useEffect(() => {
    setToast(getStudioToast());
    return subscribeStudioToast(() => setToast(getStudioToast()));
  }, []);

  useEffect(() => {
    if (!toast) return;
    const duration = STUDIO_TOAST_MS[toast.tone];
    if (duration === null) return;
    const timer = window.setTimeout(() => dismissStudioToast(toast.id), duration);
    return () => window.clearTimeout(timer);
  }, [toast]);

  useEffect(() => () => dismissStudioToast(), []);

  const Icon = toast ? ICONS[toast.tone] : null;
  return (
    <div className="studio-toast-region" role="status" aria-live="polite">
      {toast && Icon ? (
        <div
          key={toast.id}
          className="studio-toast"
          data-tone={toast.tone}
          aria-busy={toast.tone === 'working' || undefined}
        >
          <Icon size={16} strokeWidth={2.2} className="studio-toast__icon" aria-hidden="true" />
          <span className="studio-toast__text">{toast.message}</span>
          {toast.tone === 'error' ? (
            <button
              type="button"
              className="studio-toast__close"
              aria-label="Dismiss message"
              tabIndex={0}
              {...tooltipProps('Dismiss')}
              onClick={() => dismissStudioToast(toast.id)}
            >
              <XIcon size={14} aria-hidden="true" />
            </button>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
