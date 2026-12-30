import { useEffect, useEffectEvent, useRef } from 'react';
import { cn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { collectPages } from '@erp/kit/collectPages';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

export function ComposerVariantSelect({
  productId,
  value,
  onChange,
  onPending,
}: {
  readonly productId: string;
  readonly value: string;
  readonly onChange: (id: string) => void;
  readonly onPending?: (pending: boolean) => void;
}) {
  const autoPickedFor = useRef('');
  const variants = useErpResource(`entity:ProductVariant:composer:${productId}`, (signal) =>
    collectPages(
      (page, size) =>
        listEntities('ProductVariant', {
          page,
          size,
          sort: 'name',
          filter: { product_id: productId, is_active: true },
          fields: ['id', 'name', 'sku'],
          signal,
        }),
      { maxPages: Infinity },
    ),
  );
  const rows = variants.data?.items ?? [];
  const pending = !value && (!variants.data || rows.length > 0);
  const reportPending = useEffectEvent(() => onPending?.(pending));
  useEffect(() => {
    reportPending();
  }, [productId, pending]);
  const applyAuto = useEffectEvent((id: string) => {
    autoPickedFor.current = productId;
    onChange(id);
  });
  useEffect(() => {
    if (!productId || value !== '' || autoPickedFor.current === productId) return;
    if (rows.length === 1 && typeof rows[0]?.id === 'string') {
      applyAuto(rows[0].id);
    }
  }, [productId, rows, value]);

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
