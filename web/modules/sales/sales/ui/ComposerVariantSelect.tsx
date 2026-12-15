import { cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

export function ComposerVariantSelect({
  productId,
  value,
  onChange,
}: {
  readonly productId: string;
  readonly value: string;
  readonly onChange: (id: string) => void;
}) {
  const variants = useErpResource(`entity:ProductVariant:composer:${productId}`, (signal) =>
    listEntities('ProductVariant', {
      size: 100,
      sort: 'name',
      filter: { product_id: productId, is_active: true },
      fields: ['id', 'name', 'sku'],
      signal,
    }),
  );
  const rows = variants.data?.items ?? [];
  if (variants.data && rows.length === 0) return null;
  return (
    <Field label="Variant" dense required>
      <select
        className={cn(INPUT_CLS, 'erp-select')}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        required
      >
        <option value="" disabled>
          {variants.error
            ? 'Could not load variants'
            : variants.data
              ? 'Select variant'
              : 'Loading variants…'}
        </option>
        {rows.map((row) => (
          <option key={String(row.id)} value={String(row.id)}>
            {String(row['name'] ?? row['sku'] ?? row.id)}
          </option>
        ))}
      </select>
    </Field>
  );
}
