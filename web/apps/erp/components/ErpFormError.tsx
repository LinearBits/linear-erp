import { useContext, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { announce, chromeText, cn, focusRing, RADIUS_CTRL } from '@linearbits/sdk/ui';
import { RuleRefusalContext, type RefusalLink } from '@erp/hooks/ruleRefusalContext';

/** The box's words without its buttons ("Could not load the counts. Timed out"). */
function spokenText(box: HTMLElement): string {
  const copy = box.cloneNode(true) as HTMLElement;
  for (const control of copy.querySelectorAll('button, [data-rule-link]')) control.remove();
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
 * `LoadFailed` card from `HubParts` instead. A message that shows a company
 * rule's refusal ends with a link to the rule (`RuleRefusals`).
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
  const findRule = useContext(RuleRefusalContext);
  const [rule, setRule] = useState<(RefusalLink & { readonly named: boolean }) | null>(null);
  // Take focus when a new message appears, not on every re-render of rich children.
  const message = typeof children === 'string' ? children : null;
  useEffect(() => {
    if (!quiet) ref.current?.focus();
  }, [message, quiet]);
  // Before the box is painted, so that a screen reader reads message and link as one.
  useLayoutEffect(() => {
    const text = findRule && ref.current ? spokenText(ref.current) : '';
    const found = text ? (findRule?.(text) ?? null) : null;
    setRule((shown) =>
      shown?.key === found?.key ? shown : found && { ...found, named: text.includes(found.title) },
    );
  });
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
      {rule && (
        <>
          {' '}
          <Link
            data-rule-link
            to={rule.to}
            target={rule.open ? undefined : '_blank'}
            rel={rule.open ? undefined : 'noopener noreferrer'}
            title={rule.open ? 'View logic flow' : 'Opens in a new tab'}
            onClick={(event) => {
              if (
                !rule.open ||
                event.button !== 0 ||
                event.metaKey ||
                event.ctrlKey ||
                event.shiftKey ||
                event.altKey
              ) {
                return;
              }
              event.preventDefault();
              rule.open();
            }}
            className={cn(focusRing, 'rounded-sm font-medium underline underline-offset-2')}
          >
            {rule.named ? 'See the rule' : `See the rule “${rule.title}”`}
          </Link>
        </>
      )}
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
