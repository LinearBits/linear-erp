import { Field } from '@linearbits/sdk/ui';
import { RefPicker } from '@erp/components/RefPicker';
import { Segments } from '@erp/components/Segments';

export type SourceKind = 'invoice' | 'sale';

export interface PickedSource {
  readonly kind: SourceKind;
  readonly id: string;
}

const KINDS = [
  { value: 'invoice', label: 'Invoice' },
  { value: 'sale', label: 'Till sale' },
] as const satisfies readonly { value: SourceKind; label: string }[];

/** What goods were bought on: a sales invoice or a till sale. */
export function SourcePicker({
  value,
  onChange,
  error,
}: {
  readonly value: PickedSource;
  readonly onChange: (next: PickedSource) => void;
  readonly error?: string | undefined;
}) {
  const invoice = value.kind === 'invoice';
  return (
    <div className="flex flex-col gap-3">
      <Segments<SourceKind>
        label="Bought on"
        value={value.kind}
        options={KINDS}
        onChange={(kind) => onChange({ kind, id: '' })}
      />
      <Field label={invoice ? 'Invoice' : 'Till sale'} required error={error}>
        <RefPicker
          key={value.kind}
          entity={invoice ? 'Invoice' : 'Sale'}
          filter={invoice ? { invoice_type: 'sales' } : undefined}
          name="source"
          label={invoice ? 'Invoice' : 'Till sale'}
          value={value.id}
          allowCreate={false}
          placeholder={invoice ? 'Search by invoice number' : 'Search by sale number'}
          onChange={(id) => onChange({ kind: value.kind, id })}
        />
      </Field>
    </div>
  );
}

/** The picked document as the server takes it. */
export const sourcePayload = ({ kind, id }: PickedSource) =>
  kind === 'invoice' ? { invoice_id: id } : { sale_id: id };
