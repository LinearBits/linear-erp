import { createEntity, getEntity } from '@erp-platform/api/client';
import { ErpApiError } from '@erp-platform/api/http';

/** Creates `entity` with a client id once: a retry after a lost reply finds the saved record. */
export async function createRecordOnce(
  entity: string,
  id: string,
  values: Record<string, unknown>,
) {
  try {
    return await createEntity(entity, { ...values, id });
  } catch (error) {
    // A dropped response or a retry of the same draft can follow a committed record.
    if (
      error instanceof TypeError ||
      (error instanceof ErpApiError &&
        (error.status === 409 || error.status >= 500 || error.status === 0))
    ) {
      const existing = await getEntity(entity, id).catch(() => undefined);
      if (existing?.id === id) return existing;
    }
    throw error;
  }
}

export function createPurchaseDraft(id: string, values: Record<string, unknown>) {
  return createRecordOnce('PurchaseOrder', id, values);
}
