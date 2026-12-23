import { callErpFunction } from '@erp-platform/api/client';

/** Somebody an order can be put down to (`listSalespeople`). */
export interface Salesperson {
  readonly id: string;
  readonly name: string;
}

/** Fails when the server does not answer, so a till that lost its connection keeps the last answer. */
export async function fetchSalespersonAsked(signal?: AbortSignal): Promise<boolean> {
  const res = await callErpFunction<Record<string, unknown> | null>(
    'getPosFeatureSwitches',
    {},
    signal,
  );
  return res?.['salesperson'] === true;
}

export async function fetchSalespeople(signal?: AbortSignal): Promise<readonly Salesperson[]> {
  const rows = await callErpFunction<unknown>('listSalespeople', {}, signal);
  if (!Array.isArray(rows)) return [];
  const people = (rows as Record<string, unknown>[]).flatMap((row) => {
    const id = typeof row?.['employee_id'] === 'string' ? row['employee_id'] : '';
    const name = typeof row?.['name'] === 'string' ? row['name'].trim() : '';
    const number = typeof row?.['employee_number'] === 'string' ? row['employee_number'] : '';
    return id && name ? [{ id, name, number }] : [];
  });
  const seen = new Map<string, number>();
  for (const { name } of people) seen.set(name, (seen.get(name) ?? 0) + 1);
  // Two people with one name are told apart by their staff number.
  return people.map(({ id, name, number }) => ({
    id,
    name: number && (seen.get(name) ?? 0) > 1 ? `${name} (${number})` : name,
  }));
}
