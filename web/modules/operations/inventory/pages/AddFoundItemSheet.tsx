import { useState } from 'react';
import { Btn, Field, INPUT_CLS } from '@linearbits/sdk/ui';
import { pickRecordLabel } from '@erp/kit/entity';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';
import { LoadFailed } from '@erp/components/CommerceBlocks';
import { ErpFormError } from '@erp/components/ErpFormError';
import { ErpStack } from '@erp/components/PageKit';
import { RefPicker } from '@erp/components/RefPicker';
import { Sheet } from '@erp/components/Sheet';

/** An item that is on the shelf though the books do not expect it there. */
export function AddFoundItemSheet({
  onAdd,
  onClose,
}: {
  readonly onAdd: (productId: string, variantId: string) => Promise<void>;
  readonly onClose: () => void;
}) {
  const [productId, setProductId] = useState('');
  const [variantId, setVariantId] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const variants = useErpResource(
    productId ? `entity:ProductVariant:of:${productId}` : null,
    (signal) =>
      listEntities('ProductVariant', {
        size: 100,
        sort: 'name',
        filter: { product_id: productId },
        signal,
      }),
  );
  const rows = (variants.data?.items ?? []).filter(
    (row) => row['is_active'] !== false && !row['archived'],
  );
  const chosen = variantId || (rows.length === 1 ? String(rows[0]?.id) : '');

  const add = async () => {
    if (!productId) return setError('Choose the item you found.');
    if (rows.length > 0 && !chosen) return setError('Choose which variant you found.');
    setBusy(true);
    setError(null);
    try {
      await onAdd(productId, chosen);
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : 'The item was not added.');
      setBusy(false);
    }
  };

  return (
    <Sheet
      open
      onClose={onClose}
      title="Add a found item"
      subtitle="It is on the shelf, and not on the sheet"
      footer={
        <>
          <Btn variant="quiet" onClick={onClose} disabled={busy}>
            Cancel
          </Btn>
          <Btn
            variant="primary"
            type="submit"
            form="count-found-item"
            loading={busy}
            disabled={Boolean(productId) && !variants.data}
          >
            Add to the sheet
          </Btn>
        </>
      }
    >
      <ErpStack
        as="form"
        id="count-found-item"
        onSubmit={(e) => {
          e.preventDefault();
          void add();
        }}
      >
        {error && <ErpFormError>{error}</ErpFormError>}
        <Field label="Item" required>
          <RefPicker
            entity="Product"
            name="product_id"
            label="Item"
            allowCreate={false}
            required
            value={productId}
            onChange={(id) => {
              setProductId(id);
              setVariantId('');
            }}
          />
        </Field>
        {variants.error && !variants.data && (
          <LoadFailed
            what="its variants"
            error={variants.error}
            onRetry={variants.reload}
            retryLabel="Retry"
          />
        )}
        {rows.length > 0 && (
          <Field label="Variant" required>
            <select
              className={INPUT_CLS}
              value={chosen}
              onChange={(e) => setVariantId(e.target.value)}
            >
              <option value="">Choose a variant…</option>
              {rows.map((row) => (
                <option key={String(row.id)} value={String(row.id)}>
                  {pickRecordLabel(row)}
                </option>
              ))}
            </select>
          </Field>
        )}
      </ErpStack>
    </Sheet>
  );
}
