import { useId, type ComponentProps, type FormEvent, type ReactNode, type RefObject } from 'react';
import { Btn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { ErpApiError } from '@erp-platform/api/http';
import { ErpDialog, type ErpDialogSize } from '@erp/components/ErpDialog';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';
import { ManagerApproval } from './ManagerApproval';

/** A till as cashiers name it: register · session · cashier. */
export function tillLabel(session: ErpRecord): string {
  return [session['register_name'], session['session_number'], session['cashier_name']]
    .filter((v): v is string => typeof v === 'string' && v.trim() !== '')
    .join(' · ');
}

/** The marker the server puts in a refusal's details (`{ reason: 'recount_required' }`). */
export function refusalReason(err: unknown): string | null {
  if (!(err instanceof ErpApiError) || !err.details || typeof err.details !== 'object') return null;
  const reason = (err.details as Record<string, unknown>)['reason'];
  return typeof reason === 'string' ? reason : null;
}

/**
 * Centered compact dialog form for till controls (Open Till, Cash In/Out,
 * Close Till): Cancel & Submit in footer, Enter submits, dirty-check on leave.
 */
export function SheetForm({
  onClose,
  title,
  subtitle,
  leading,
  size = 'medium',
  padded = true,
  submitLabel,
  busy,
  dirty = false,
  formRef,
  onSubmit,
  approval,
  children,
}: {
  readonly onClose: () => void;
  readonly title: string;
  readonly subtitle?: string | undefined;
  readonly leading?: ReactNode;
  readonly size?: ErpDialogSize | undefined;
  readonly padded?: boolean | undefined;
  readonly submitLabel: string;
  readonly busy: boolean;
  readonly dirty?: boolean | undefined;
  readonly formRef?: RefObject<HTMLFormElement | null> | undefined;
  readonly onSubmit: () => void;
  readonly approval?:
    | (ComponentProps<typeof ManagerApproval> & { readonly onEdit: () => void })
    | undefined;
  readonly children: ReactNode;
}) {
  const formId = useId();
  const { guard, prompt } = useUnsavedChanges(dirty);
  const leave = () => guard(onClose);
  return (
    <ErpDialog
      open
      onClose={busy ? () => undefined : leave}
      size={size}
      hue="emerald"
      padded={padded}
      title={title}
      subtitle={subtitle}
      leading={leading}
      footer={
        <>
          <Btn variant="quiet" onClick={leave} disabled={busy}>
            Cancel
          </Btn>
          {approval ? (
            <Btn variant="quiet" onClick={approval.onEdit} disabled={busy}>
              Edit details
            </Btn>
          ) : (
            <Btn variant="primary" type="submit" form={formId} loading={busy}>
              {busy ? 'Working…' : submitLabel}
            </Btn>
          )}
        </>
      }
    >
      <form
        ref={formRef}
        id={formId}
        inert={approval ? true : undefined}
        noValidate
        className={padded ? 'flex flex-col gap-3' : 'flex flex-col'}
        onSubmit={(event: FormEvent) => {
          event.preventDefault();
          if (!busy && !approval) onSubmit();
        }}
      >
        {children}
      </form>
      {approval && (
        <div className={padded ? 'mt-3' : 'border-t border-edge p-4'}>
          <ManagerApproval {...approval} />
        </div>
      )}
      {prompt}
    </ErpDialog>
  );
}
