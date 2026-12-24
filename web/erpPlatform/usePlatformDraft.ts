import { useEffect } from 'react';
import { useUnsavedChanges } from '@linearbits/sdk/ui';

export type PlatformDraftGuard = (leave: () => void) => void;
export type RegisterPlatformDraft = (guard: PlatformDraftGuard | null) => void;

export function usePlatformDraft(
  dirty: boolean,
  register: RegisterPlatformDraft | undefined,
  description: string,
) {
  const state = useUnsavedChanges(dirty, { body: description, cancelLabel: 'Keep editing' });
  const { guard } = state;
  useEffect(() => {
    if (!dirty || !register) return undefined;
    register(guard);
    return () => register(null);
  }, [dirty, guard, register]);
  return state;
}
