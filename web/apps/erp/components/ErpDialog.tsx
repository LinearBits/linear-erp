import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type ComponentProps,
  type ReactNode,
  type RefObject,
} from 'react';
import {
  Btn,
  chromeText,
  cn,
  DialogDiscardBar,
  DialogFooter,
  DialogHeader,
  DialogShortcutHint,
  LoadingLine,
  SectionedDialog,
  useModuleScreen,
  type DialogSize,
} from '@linearbits/sdk/ui';
import './erpDialogs.css';

const DialogCloseContext = createContext<{
  readonly close: (leave?: () => void) => void;
  readonly busy: boolean;
} | null>(null);

export type ErpDialogSize = DialogSize;

/** Cancel button wired to the enclosing `ErpDialog` dirty guard and busy lock. */
export function ErpDialogCancel({
  size = 'sm',
  onLeave,
  children = 'Cancel',
}: {
  readonly size?: ComponentProps<typeof Btn>['size'] | undefined;
  readonly onLeave?: (() => void) | undefined;
  readonly children?: ReactNode;
}) {
  const ctx = useContext(DialogCloseContext);
  return (
    <Btn
      variant="quiet"
      size={size}
      onClick={() => ctx?.close(onLeave)}
      disabled={!ctx || ctx.busy}
    >
      {children}
    </Btn>
  );
}

/**
 * Centered ERP dialog built on `SectionedDialog`, propagating the active
 * module hue (`data-erp-hue`) and ERP density (`data-density`) across the
 * portal boundary so `--eh-*` accent tokens render consistently even inside
 * whole-window POS registers.
 */
export function ErpDialog({
  open,
  onClose,
  title,
  subtitle,
  leading,
  headerActions,
  tabs,
  footer,
  shortcutHint,
  size = 'medium',
  role = 'dialog',
  hue: hueOverride,
  scrollResetKey,
  sideRail,
  sideRailOpen,
  sideRailClassName,
  onSubmitShortcut,
  loading = false,
  dirty = false,
  discardBody,
  busy = false,
  closeOnBackdrop = true,
  closeOnEscape = true,
  restoreFocusTo,
  padded = true,
  bodyClassName,
  className,
  children,
}: {
  readonly open: boolean;
  readonly onClose: () => void;
  readonly title: string;
  readonly subtitle?: string | undefined;
  readonly leading?: ReactNode;
  readonly headerActions?: ReactNode;
  readonly tabs?: ReactNode;
  readonly footer?: ReactNode;
  readonly shortcutHint?: ReactNode;
  readonly size?: DialogSize | undefined;
  readonly role?: 'dialog' | 'alertdialog' | undefined;
  readonly hue?: string | undefined;
  readonly scrollResetKey?: unknown;
  readonly sideRail?: ReactNode;
  readonly sideRailOpen?: boolean | undefined;
  readonly sideRailClassName?: string | undefined;
  readonly onSubmitShortcut?: (() => void) | undefined;
  readonly loading?: boolean | undefined;
  readonly dirty?: boolean | undefined;
  readonly discardBody?: string | undefined;
  readonly busy?: boolean | undefined;
  readonly closeOnBackdrop?: boolean | undefined;
  readonly closeOnEscape?: boolean | undefined;
  readonly restoreFocusTo?: RefObject<HTMLElement | null> | undefined;
  /** False for edge-to-edge 2-column cockpit layouts that manage their own internal scroll panes. */
  readonly padded?: boolean | undefined;
  readonly bodyClassName?: string | undefined;
  readonly className?: string | undefined;
  readonly children: ReactNode;
}) {
  const titleId = useId();
  const screenHue = useModuleScreen()?.hue;
  const hue = hueOverride ?? screenHue ?? 'emerald';
  const erpDensity =
    typeof document !== 'undefined' ? document.documentElement.dataset['erpDensity'] : undefined;
  const density = erpDensity === 'compact' || erpDensity === 'spacious' ? erpDensity : undefined;
  const contentRef = useRef<HTMLDivElement>(null);
  const bodyRef = useRef<HTMLDivElement>(null);
  const [confirmingDiscard, setConfirmingDiscard] = useState(false);

  useEffect(() => {
    if (!open || !dirty) setConfirmingDiscard(false);
  }, [open, dirty]);

  useEffect(() => {
    if (scrollResetKey !== undefined && bodyRef.current) {
      bodyRef.current.scrollTop = 0;
    }
  }, [scrollResetKey]);

  const autoSubmit = useCallback(() => {
    if (onSubmitShortcut) {
      onSubmitShortcut();
      return;
    }
    const forms = contentRef.current?.querySelectorAll<HTMLFormElement>('form');
    if (forms?.length === 1) {
      forms[0]!.requestSubmit();
    }
  }, [onSubmitShortcut]);

  const requestClose = useCallback(() => {
    if (busy) return;
    if (dirty) {
      setConfirmingDiscard((showing) => !showing);
      return;
    }
    onClose();
  }, [busy, dirty, onClose]);

  const close = useCallback(
    (leave?: () => void) => {
      if (busy) return;
      if (leave) {
        if (dirty) {
          setConfirmingDiscard((showing) => !showing);
          return;
        }
        leave();
        return;
      }
      requestClose();
    },
    [busy, dirty, requestClose],
  );
  const closing = useMemo(() => ({ close, busy }), [close, busy]);

  return (
    <DialogCloseContext.Provider value={closing}>
      <SectionedDialog
        open={open}
        onClose={requestClose}
        size={size}
        role={role}
        labelledBy={titleId}
        describedBy={subtitle ? `${titleId}-desc` : undefined}
        closeOnBackdrop={closeOnBackdrop}
        closeOnEscape={closeOnEscape}
        restoreFocusTo={restoreFocusTo}
        sideRail={sideRail}
        sideRailOpen={sideRailOpen}
        sideRailClassName={sideRailClassName}
        dirty={false}
        busy={busy}
        discardMessage={discardBody ?? 'You have unsaved changes. Discard them?'}
        onSubmitShortcut={autoSubmit}
        className={className}
      >
        <div
          ref={contentRef}
          data-erp-hue={hue}
          data-density={density}
          className="erp-dialog flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden"
        >
          <div className="relative shrink-0">
            <DialogHeader
              id={titleId}
              title={title}
              description={subtitle}
              descriptionId={subtitle ? `${titleId}-desc` : undefined}
              leading={leading}
              actions={headerActions}
              onClose={busy ? undefined : requestClose}
              closeLabel="Close dialog"
            />
            <LoadingLine
              loading={loading}
              label="Loading dialog"
              className="absolute inset-x-0 bottom-0 z-20"
            />
          </div>
          {tabs}
          <div
            ref={bodyRef}
            className={cn(
              '@container min-h-0 flex-1 overflow-y-auto overscroll-contain',
              padded ? 'erp-dialog-body' : 'flex flex-col overflow-hidden p-0',
              bodyClassName,
            )}
          >
            {children}
          </div>
          {confirmingDiscard ? (
            <DialogDiscardBar
              message={discardBody ?? 'You have unsaved changes. Discard them?'}
              onKeepEditing={() => setConfirmingDiscard(false)}
              onDiscard={() => {
                setConfirmingDiscard(false);
                onClose();
              }}
            />
          ) : footer ? (
            <DialogFooter>
              {shortcutHint !== undefined ? (
                shortcutHint ? (
                  <div className={cn(chromeText.xs, 'me-auto flex min-w-0 items-center gap-2')}>
                    {shortcutHint}
                  </div>
                ) : null
              ) : onSubmitShortcut ? (
                <DialogShortcutHint className="me-auto" />
              ) : null}
              {footer}
            </DialogFooter>
          ) : null}
        </div>
      </SectionedDialog>
    </DialogCloseContext.Provider>
  );
}
