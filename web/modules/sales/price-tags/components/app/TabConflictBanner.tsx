import { CopyPlusIcon, GitMergeIcon, RotateCwIcon, TriangleAlertIcon } from 'lucide-react';
import { Btn } from '@linearbits/sdk/ui';
import type { TabConflictKind } from '../../store/persistence';
import './tabConflictBanner.css';
import type { JSX } from 'react';

const COPY: Record<TabConflictKind, { title: string; hint: string }> = {
  changed: {
    title: 'This project was changed in another tab or on another device.',
    hint: 'Saving here is paused. Compare & merge label by label, reload the latest version, or save yours as a copy.',
  },
  deleted: {
    title: 'This project was deleted in another tab.',
    hint: 'Saving here is paused. Reload returns to the dashboard; Keep mine saves yours as a new project.',
  },
};

export function TabConflictBanner({
  kind,
  keepFailed,
  onReload,
  onKeepMine,
  onMerge,
}: {
  kind: TabConflictKind;
  keepFailed: boolean;
  onReload(): void;
  onKeepMine(): void;
  onMerge?: (() => void) | undefined;
}): JSX.Element {
  const copy = COPY[kind];
  return (
    <div className="tab-conflict" role="alert">
      <TriangleAlertIcon size={16} aria-hidden="true" className="tab-conflict__icon" />
      <p className="tab-conflict__body">
        <strong>{copy.title}</strong>{' '}
        <span>
          {keepFailed ? "Couldn't save your copy — browser storage may be full." : copy.hint}
        </span>
      </p>
      <div className="tab-conflict__actions">
        {kind === 'changed' && onMerge && (
          <Btn type="button" variant="ghost" size="sm" onClick={onMerge}>
            <GitMergeIcon size={14} aria-hidden="true" />
            Compare &amp; merge
          </Btn>
        )}
        <Btn type="button" variant="ghost" size="sm" onClick={onReload}>
          <RotateCwIcon size={14} aria-hidden="true" />
          Reload
        </Btn>
        <Btn type="button" variant="primary" size="sm" onClick={onKeepMine}>
          <CopyPlusIcon size={14} aria-hidden="true" />
          Keep mine
        </Btn>
      </div>
    </div>
  );
}
