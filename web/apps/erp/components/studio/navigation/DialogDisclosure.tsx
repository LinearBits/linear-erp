import { createContext, useContext, useId, useState, type ReactNode } from 'react';
import { ChevronDownIcon } from 'lucide-react';
import { chromeText, cn, focusRing } from '@linearbits/sdk/ui';

interface DialogDisclosureContextValue {
  readonly open: boolean;
  readonly toggle: () => void;
  readonly contentId: string;
}

const DialogDisclosureContext = createContext<DialogDisclosureContextValue | null>(null);

function useDisclosure() {
  const ctx = useContext(DialogDisclosureContext);
  if (!ctx) throw new Error('DialogDisclosure parts must be used inside DialogDisclosure');
  return ctx;
}

export interface DialogDisclosureProps {
  readonly defaultOpen?: boolean | undefined;
  readonly open?: boolean | undefined;
  readonly onOpenChange?: ((open: boolean) => void) | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}

/**
 * DialogDisclosure — accessible compound disclosure trigger + content pair
 * tuned for inline help, warning breakdowns, and expandable dialog options.
 *
 * Adapted from Supabase `packages/ui-patterns/src/DialogDisclosure.tsx`
 * (Apache-2.0).
 */
export function DialogDisclosure({
  defaultOpen = false,
  open: controlledOpen,
  onOpenChange,
  className,
  children,
}: DialogDisclosureProps) {
  const [uncontrolledOpen, setUncontrolledOpen] = useState(defaultOpen);
  const contentId = useId();
  const open = controlledOpen ?? uncontrolledOpen;

  const toggle = () => {
    const next = !open;
    if (controlledOpen === undefined) setUncontrolledOpen(next);
    onOpenChange?.(next);
  };

  return (
    <DialogDisclosureContext.Provider value={{ open, toggle, contentId }}>
      <div className={cn('w-full', className)}>{children}</div>
    </DialogDisclosureContext.Provider>
  );
}

export function DialogDisclosureTrigger({
  icon,
  className,
  children,
}: {
  readonly icon?: ReactNode | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  const { open, toggle, contentId } = useDisclosure();
  return (
    <button
      tabIndex={0}
      type="button"
      aria-expanded={open}
      aria-controls={contentId}
      onClick={toggle}
      className={cn(
        focusRing,
        chromeText.sm,
        'flex w-full cursor-pointer items-center justify-between gap-2 rounded-[calc(var(--radius)-2px)] px-2 py-1.5 text-start text-ink2 transition-colors hover:bg-surface-100 hover:text-ink motion-reduce:transition-none',
        className,
      )}
    >
      <span>{children}</span>
      <span aria-hidden="true" className="shrink-0">
        {icon ?? (
          <ChevronDownIcon
            className={cn(
              'size-4 transition-transform duration-150 motion-reduce:transition-none',
              open && 'rotate-180',
            )}
          />
        )}
      </span>
    </button>
  );
}

export function DialogDisclosureContent({
  className,
  children,
}: {
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  const { open, contentId } = useDisclosure();
  if (!open) return null;
  return (
    <div id={contentId} className={cn('px-2 pt-1.5 pb-2', className)}>
      {children}
    </div>
  );
}
