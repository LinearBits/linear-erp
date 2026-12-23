import { useSyncExternalStore } from 'react';
import { CloudOffIcon } from 'lucide-react';
import {
  dismissLocalOnly,
  localOnlyReason,
  subscribeLocalOnly,
  type LocalOnlyReason,
} from '../../store/projectCloud';
import { useProjectStore } from '../../store/projectStore';
import './tabConflictBanner.css';
import type { JSX } from 'react';

const COPY: Record<LocalOnlyReason, string> = {
  'too-large': 'This project is saved on this device only because it is too large to sync.',
  full: 'This project is saved on this device only because your account storage is full.',
};

/** Says, until dismissed, that the open project could not be stored in the cloud. */
export function LocalOnlyNotice(): JSX.Element | null {
  const id = useProjectStore((state) => state.meta.id);
  const reason = useSyncExternalStore(
    subscribeLocalOnly,
    () => localOnlyReason(id),
    () => null,
  );
  if (!reason) return null;
  return (
    <div className="tab-conflict" role="status">
      <CloudOffIcon size={16} aria-hidden="true" className="tab-conflict__icon" />
      <p className="tab-conflict__body">{COPY[reason]}</p>
      <div className="tab-conflict__actions">
        <button
          tabIndex={0}
          type="button"
          className="button button--small"
          onClick={() => dismissLocalOnly(id)}
        >
          Dismiss
        </button>
      </div>
    </div>
  );
}
