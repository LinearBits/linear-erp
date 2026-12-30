import { useCallback, useSyncExternalStore, type JSX } from 'react';
import { CloudOffIcon } from 'lucide-react';
import { useAppRuntime } from '@/lib/runtime/RuntimeContext';
import {
  dismissLocalOnly,
  localOnlyReason,
  subscribeLocalOnly,
  type LocalOnlyReason,
} from '../../store/projectCloud';
import { useProjectStore } from '../../store/projectStore';
import './tabConflictBanner.css';

const COPY: Record<LocalOnlyReason, string> = {
  unavailable: 'This server cannot verify project versions. Your edits are saved on this device.',
  conflict:
    'Another device changed this project. Your edits are saved here. Reopen the studio to compare the copies.',
  'too-large': 'This project is saved on this device only because it is too large to sync.',
  full: 'This project is saved on this device only because your account storage is full.',
};

/** Says, until dismissed, that the open project could not be stored in the cloud. */
export function LocalOnlyNotice(): JSX.Element | null {
  const runtime = useAppRuntime();
  const id = useProjectStore((state) => state.meta.id);
  const subscribe = useCallback(
    (listener: () => void) => subscribeLocalOnly(listener, runtime),
    [runtime],
  );
  const getSnapshot = useCallback(() => localOnlyReason(id, runtime), [id, runtime]);
  const reason = useSyncExternalStore(subscribe, getSnapshot, () => null);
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
          onClick={() => dismissLocalOnly(id, runtime)}
        >
          Dismiss
        </button>
      </div>
    </div>
  );
}
