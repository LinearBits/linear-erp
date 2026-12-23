import { Fragment, useEffect, useId } from 'react';
import type { JSX } from 'react';
import { XIcon } from 'lucide-react';
import { useModalDialog } from '../../hooks/useModalDialog';
import { tooltipProps } from '../app/useTooltip';
import { SHORTCUT_GROUPS, detectShortcutPlatform, formatShortcut } from './editorChrome';
import './studioTools.css';

const PLATFORM = detectShortcutPlatform();

export function ShortcutDialog({
  open,
  onClose,
}: {
  open: boolean;
  onClose(): void;
}): JSX.Element | null {
  const dialogRef = useModalDialog<HTMLDivElement>(open, onClose);
  const titleId = useId();
  useEffect(() => {
    if (!open) return;
    const close = (event: KeyboardEvent) => {
      if (event.key === '?') onClose();
    };
    document.addEventListener('keydown', close);
    return () => document.removeEventListener('keydown', close);
  }, [onClose, open]);
  if (!open) return null;
  return (
    <div
      className="dialog-backdrop"
      onMouseDown={(event) => {
        if (event.target === event.currentTarget) onClose();
      }}
    >
      <div
        ref={dialogRef}
        className="dialog shortcut-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        tabIndex={-1}
      >
        <div className="dialog__header">
          <h2 id={titleId}>Keyboard shortcuts</h2>
          <button
            type="button"
            className="dialog__close"
            onClick={onClose}
            aria-label="Close keyboard shortcuts"
            tabIndex={0}
            {...tooltipProps('Close', 'esc')}
          >
            <XIcon size={18} />
          </button>
        </div>
        <div className="dialog__body shortcut-dialog__grid">
          {SHORTCUT_GROUPS.map((group) => (
            <section key={group.name} aria-label={group.name}>
              <h3>{group.name}</h3>
              <dl>
                {group.entries.map((entry) => (
                  <div key={entry.label} className="shortcut-dialog__row">
                    <dt>{entry.label}</dt>
                    <dd>
                      {entry.keys.map((combo, index) => (
                        <Fragment key={combo}>
                          {index > 0 ? <span className="shortcut-dialog__or">/</span> : null}
                          <kbd>{formatShortcut(combo, PLATFORM)}</kbd>
                        </Fragment>
                      ))}
                    </dd>
                  </div>
                ))}
              </dl>
            </section>
          ))}
        </div>
        <div className="dialog__footer shortcut-dialog__footer">
          <span className="dialog__hint">
            Press <kbd>?</kbd> anywhere on the canvas to open this list.
          </span>
          <button tabIndex={0} type="button" className="button" onClick={onClose}>
            Done
          </button>
        </div>
      </div>
    </div>
  );
}
