import { useEffect, useRef, type ReactNode } from 'react';
import { announce, chromeText, cn, RADIUS_CTRL } from '@linearbits/sdk/ui';

/** The box's words without its buttons ("Could not load the counts. Timed out"). */
function spokenText(box: HTMLElement): string {
  const copy = box.cloneNode(true) as HTMLElement;
  for (const control of copy.querySelectorAll('button')) control.remove();
  return (copy.textContent ?? '').replace(/\s+/g, ' ').trim();
}

/**
 * The one inline error box ERP forms and sheets use; takes focus when it
 * appears. `quiet` makes it a status that never takes focus (a background
 * refresh that failed over data still on screen, a read whose failure must not
 * pull focus from a field in use). A quiet box's own live region is off: it is
 * spoken once, politely, through `announce()`, and again only when its words
 * change; quiet failures that arrive together are spoken as one sentence. A
 * spot whose page already raised the failure wants the silent `quiet`
 * `LoadFailed` card from `HubParts` instead.
 */
export function ErpFormError({
  id,
  children,
  className,
  quiet = false,
}: {
  readonly id?: string | undefined;
  readonly children: ReactNode;
  readonly className?: string | undefined;
  readonly quiet?: boolean | undefined;
}) {
  const ref = useRef<HTMLParagraphElement>(null);
  const spoken = useRef<string | null>(null);
  // Take focus when a new message appears, not on every re-render of rich children.
  const message = typeof children === 'string' ? children : null;
  useEffect(() => {
    if (!quiet) ref.current?.focus();
  }, [message, quiet]);
  useEffect(() => {
    const box = ref.current;
    if (!box) return;
    const text = spokenText(box);
    if (text === spoken.current) return;
    spoken.current = text;
    if (quiet) announce(text, 'polite', { merge: true });
  });
  return (
    <p
      ref={ref}
      id={id}
      role={quiet ? 'status' : 'alert'}
      aria-live={quiet ? 'off' : undefined}
      tabIndex={-1}
      className={cn(
        chromeText.sm,
        'border border-bad/40 bg-badbg px-3 py-2 text-bad outline-none',
        RADIUS_CTRL,
        className,
      )}
    >
      {children}
    </p>
  );
}

const INVALID = '[aria-invalid="true"],input:invalid,select:invalid,textarea:invalid';
const ARIA_INVALID = '[aria-invalid="true"]';

/**
 * After a failed submit: scrolls the first invalid control in `root` (marked
 * `aria-invalid="true"` or failing its own constraints) to the middle of the
 * view and focuses it. Returns false when every control is valid. `ariaOnly`
 * looks only at `aria-invalid="true"`, for a `noValidate` form that runs its
 * own checks (a value the browser rejects but the form accepts never takes
 * focus from the field really in error).
 */
export function focusFirstInvalid(
  root: HTMLElement | null,
  { ariaOnly = false }: { readonly ariaOnly?: boolean | undefined } = {},
): boolean {
  const target = root?.querySelector<HTMLElement>(ariaOnly ? ARIA_INVALID : INVALID);
  if (!target) return false;
  target.scrollIntoView?.({ block: 'center' });
  target.focus({ preventScroll: true });
  return true;
}
