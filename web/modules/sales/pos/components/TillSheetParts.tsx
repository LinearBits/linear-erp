import { useId, type ComponentProps, type FormEvent, type ReactNode, type RefObject } from 'react';
import { Btn } from '@linearbits/sdk/ui';
import type { ErpRecord } from '@erp/kit/entity';
import { ErpApiError } from '@erp-platform/api/http';
import { ManagerApproval } from './ManagerApproval';
import { Sheet } from '@erp/components/Sheet';
import { useUnsavedChanges } from '@erp/components/UnsavedChanges';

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
 * A till sheet's form: Cancel and the submit button in the footer, Enter
 * submits, and a `dirty` form asks before Cancel, Escape, or the close button
 * drop what was typed.
 */
export function SheetForm({
  onClose,
  title,
  subtitle,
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
    <Sheet
      open
      onClose={busy ? () => undefined : leave}
      title={title}
      subtitle={subtitle}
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
        className="flex flex-col gap-3"
        onSubmit={(event: FormEvent) => {
          event.preventDefault();
          if (!busy && !approval) onSubmit();
        }}
      >
        {children}
      </form>
      {approval && <ManagerApproval {...approval} />}
      {prompt}
    </Sheet>
  );
}
