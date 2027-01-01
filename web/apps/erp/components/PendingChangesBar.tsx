import { useEffect, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { Btn, chromeText, cn } from '@linearbits/sdk/ui';
import { shortcutHint } from '@/lib/utils/keyboard';
import { isBehindModal } from './pageKeys';

export interface PendingChangesBarProps {
  /** Number of unsaved changes (0 hides the bar). */
  readonly count: number;
  readonly onSave: () => void | Promise<void>;
  readonly onDiscard: () => void;
  readonly isSaving?: boolean | undefined;
  readonly saveDisabled?: boolean | undefined;
  readonly message?: ReactNode | undefined;
  readonly saveLabel?: string | undefined;
  readonly discardLabel?: string | undefined;
  /** Bind Cmd/Ctrl+S while visible and no modal dialog is open. Defaults to true. */
  readonly keyboardShortcut?: boolean | undefined;
  readonly className?: string | undefined;
}

/**
 * Supabase-Studio-style floating bottom-center pending changes bar (ported from
 * archived linear-erp `PendingChangesBar`). Appears whenever a settings or
 * composer view has unsaved edits, offering Discard and Save (`Cmd/Ctrl+S`).
 */
export function PendingChangesBar({
  count,
  onSave,
  onDiscard,
  isSaving = false,
  saveDisabled = false,
  message,
  saveLabel = 'Save changes',
  discardLabel = 'Discard',
  keyboardShortcut = true,
  className,
}: PendingChangesBarProps) {
  const visible = count > 0;

  useEffect(() => {
    if (!visible || !keyboardShortcut) return undefined;
    const onKeyDown = (event: KeyboardEvent) => {
      if (isBehindModal()) return;
      if ((event.metaKey || event.ctrlKey) && !event.altKey && event.key.toLowerCase() === 's') {
        event.preventDefault();
        if (!isSaving && !saveDisabled && !event.repeat) void onSave();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [visible, keyboardShortcut, isSaving, saveDisabled, onSave]);

  if (!visible) return null;

  const content = (
    <div
      role="status"
      aria-live="polite"
      data-print="hide"
      className={cn(
        'erp-pending-bar fixed bottom-[max(1rem,env(safe-area-inset-bottom))] left-1/2 z-[var(--z-chrome)] flex max-w-[calc(100vw-2rem)] -translate-x-1/2 flex-wrap items-center gap-2.5 rounded-full border border-border-overlay bg-overlay/95 px-4 py-2 text-ink shadow-theme-lg',
        className,
      )}
    >
      <span className="inline-flex items-center gap-2">
        <span aria-hidden="true" className="size-2 shrink-0 rounded-full bg-warn" />
        <span className={cn(chromeText.xs, 'font-medium text-ink')}>
          {message ?? `${count} unsaved ${count === 1 ? 'change' : 'changes'}`}
        </span>
      </span>
      <div className="flex items-center gap-1.5">
        <Btn size="xs" variant="quiet" disabled={isSaving} onClick={onDiscard}>
          {discardLabel}
        </Btn>
        <Btn
          size="xs"
          variant="primary"
          loading={isSaving}
          disabled={saveDisabled}
          onClick={() => void onSave()}
        >
          <span>{isSaving ? 'Saving…' : saveLabel}</span>
          {keyboardShortcut && !isSaving && !saveDisabled && (
            <kbd className="erp-kbd ms-1 hidden sm:inline-block">{shortcutHint('S')}</kbd>
          )}
        </Btn>
      </div>
    </div>
  );

  return typeof document === 'undefined' ? content : createPortal(content, document.body);
}
