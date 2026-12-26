import { Btn, chromeText, cn, Field } from '@linearbits/sdk/ui';
import type { ErpEntityAction } from '@erp/kit/entity';
import { useEdited } from '@erp/hooks/useEdited';
import { useErpCan } from '@erp/hooks/useErpSession';
import { FieldInput } from '@erp/components/EntityForm';
import { ErpFormError } from '@erp/components/ErpFormError';
import { Sheet, SheetCancel } from '@erp/components/Sheet';

/** One step of a document that asks for a value first (a credit note's invoice, a warehouse). */
export function DocumentActionSheet({
  action,
  subtitle,
  value,
  error,
  busy,
  onChange,
  onRun,
  onClose,
}: {
  readonly action: ErpEntityAction;
  readonly subtitle: string;
  readonly value: string | boolean;
  readonly error: string | null;
  readonly busy: boolean;
  readonly onChange: (value: string | boolean) => void;
  readonly onRun: () => void;
  readonly onClose: () => void;
}) {
  const can = useErpCan();
  const input = action.input;
  const dirty = useEdited(value);
  if (!input) return null;
  return (
    <Sheet
      open
      title={action.label}
      subtitle={subtitle}
      onClose={onClose}
      dirty={dirty}
      busy={busy}
      footer={
        <>
          <SheetCancel>{action.danger ? 'Keep it' : 'Cancel'}</SheetCancel>
          <Btn variant={action.danger ? 'danger' : 'primary'} loading={busy} onClick={onRun}>
            {action.label}
          </Btn>
        </>
      }
    >
      <div className="flex flex-col gap-3">
        {error && <ErpFormError>{error}</ErpFormError>}
        {action.confirm && <p className={cn(chromeText.sm, 'text-ink2')}>{action.confirm}</p>}
        {(input.refEntity !== 'Warehouse' || can('warehouse:view')) && (
          <Field label={input.label} hint={input.hint}>
            <FieldInput field={input} value={value} onChange={onChange} />
          </Field>
        )}
      </div>
    </Sheet>
  );
}
