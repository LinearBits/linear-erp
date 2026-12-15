import { useCallback, useEffect, useRef, useState, type RefObject } from 'react';
import { focusFirstInvalid } from '@erp/components/ErpFormError';
import { focusLost, useFocusRescue } from '@erp/components/focusRescue';

interface DraftState<D> {
  readonly key: string;
  readonly saved: D;
  readonly draft: D;
}

/**
 * A settings form's draft against its last saved values. New saved values (a
 * reload that changed them) reset both in place, without remounting the form,
 * so focus stays where it was; `markSaved` takes the submitted values as saved
 * at once, so the form is clean the moment a save succeeds.
 */
export function useSettingsDraft<D>(initial: D) {
  const key = JSON.stringify(initial);
  const [state, setState] = useState<DraftState<D>>({ key, saved: initial, draft: initial });
  let current = state;
  if (state.key !== key) {
    current = { key, saved: initial, draft: initial };
    setState(current);
  }
  const setDraft = useCallback(
    (update: (draft: D) => D) => setState((s) => ({ ...s, draft: update(s.draft) })),
    [],
  );
  return {
    draft: current.draft,
    saved: current.saved,
    dirty: JSON.stringify(current.draft) !== JSON.stringify(current.saved),
    setDraft,
    discard: () => setState((s) => ({ ...s, draft: s.saved })),
    markSaved: (values: D) => setState((s) => ({ ...s, saved: values })),
  };
}

/**
 * Keeps keyboard focus in a settings form across a save or a discard. `hold()`
 * notes the focused control and arms `useFocusRescue` on the form, so a control
 * the action removes or disables while it holds focus hands focus to the form
 * (ringed). Once `busy` is over, a field disabled only for the save gets focus
 * back, unless something else (an error) has taken it since.
 */
export function useFocusKeeper(form: RefObject<HTMLElement | null>, busy: boolean) {
  const arm = useFocusRescue(form, { fallback: form });
  const held = useRef<Element | null>(null);
  useEffect(() => {
    const previous = held.current;
    if (busy || !previous) return;
    held.current = null;
    if (
      previous instanceof HTMLElement &&
      previous !== document.body &&
      previous.isConnected &&
      !previous.matches(':disabled') &&
      (focusLost() || document.activeElement === form.current)
    )
      previous.focus();
  }, [busy, form]);
  return useCallback(() => {
    held.current = document.activeElement;
    arm(form);
  }, [arm, form]);
}

type FieldErrors = Readonly<Record<string, string>>;
const NO_ERRORS: FieldErrors = {};

/**
 * Per-field errors from a form's last submit. They belong to the saved values
 * they were checked against (`baseline` from `useSettingsDraft`), so a reload
 * that resets the draft drops them too; `clear(key)` drops one field's error
 * once it is edited, `clear()` all of them.
 */
export function useFieldErrors(baseline: unknown) {
  const [state, setState] = useState<{ readonly against: unknown; readonly errors: FieldErrors }>({
    against: undefined,
    errors: NO_ERRORS,
  });
  const report = useCallback(
    (errors: FieldErrors) => setState({ against: baseline, errors }),
    [baseline],
  );
  const clear = useCallback(
    (key?: string) =>
      setState((s) => {
        if (key === undefined) return { against: undefined, errors: NO_ERRORS };
        if (!(key in s.errors)) return s;
        const { [key]: _cleared, ...rest } = s.errors;
        return { ...s, errors: rest };
      }),
    [],
  );
  return { errors: state.against === baseline ? state.errors : NO_ERRORS, report, clear };
}

/**
 * A failed save's message. Like field errors it belongs to the saved values
 * it was about (`baseline` from `useSettingsDraft`), so a reload that resets
 * the draft drops it with them.
 */
export function useSaveError(baseline: unknown) {
  const [state, setState] = useState<{
    readonly against: unknown;
    readonly message: string | null;
  }>({ against: undefined, message: null });
  const setError = useCallback(
    (message: string | null) => setState({ against: baseline, message }),
    [baseline],
  );
  return [state.against === baseline ? state.message : null, setError] as const;
}

/** `report()` after a submit that failed validation: the first invalid field takes focus once drawn. */
export function useInvalidFocus(form: RefObject<HTMLElement | null>): () => void {
  const [failures, setFailures] = useState(0);
  useEffect(() => {
    if (failures > 0) focusFirstInvalid(form.current);
  }, [failures, form]);
  return useCallback(() => setFailures((n) => n + 1), []);
}

/** Reports a form's unsaved state to the page that may drop it (a switcher between forms). */
export function useReportDirty(
  dirty: boolean,
  onDirtyChange: ((dirty: boolean) => void) | undefined,
): void {
  useEffect(() => {
    if (!onDirtyChange) return undefined;
    onDirtyChange(dirty);
    return () => onDirtyChange(false);
  }, [dirty, onDirtyChange]);
}
