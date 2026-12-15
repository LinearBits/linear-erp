import { useCallback, type MouseEvent } from 'react';
import { useNavigate } from 'react-router-dom';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';

/**
 * Unsaved designer changes: the browser asks before the tab closes or reloads,
 * and `leaveVia(to)` is a link's click handler that asks "Discard changes?"
 * before a plain click leaves the designer (a click that opens a new tab or
 * window goes through). Render `prompt` once.
 */
export function useLeaveGuard(dirty: boolean) {
  const navigate = useNavigate();
  const { guard, prompt } = useUnsavedChanges(dirty, {
    body: 'Changes to this workflow have not been saved.',
  });
  const leaveVia = useCallback(
    (to: string) => (event: MouseEvent<HTMLAnchorElement>) => {
      if (!dirty || event.defaultPrevented || event.button !== 0) return;
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      event.preventDefault();
      guard(() => void navigate(to));
    },
    [dirty, guard, navigate],
  );
  return { leaveVia, prompt } as const;
}
