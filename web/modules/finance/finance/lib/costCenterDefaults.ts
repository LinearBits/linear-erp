/** Which warehouse and till is booked to which cost center (`getCostCenterDefaults`). */

export type CostSourceType = 'warehouse' | 'register';

export interface CostCenterDefault {
  readonly source_type: CostSourceType;
  readonly source_id: string;
  readonly cost_center_id: string;
}

export interface CostCenterDefaults {
  readonly defaults: readonly CostCenterDefault[] | null;
}

export interface CostSourceRow {
  readonly id: string;
  readonly name: string;
  readonly note: string;
  readonly costCenterId: string;
}

const text = (value: unknown): string => (typeof value === 'string' ? value.trim() : '');

/** The warehouses, or the tills, with the cost center each is booked to. */
export function costSourceRows(
  items: readonly Readonly<Record<string, unknown>>[],
  defaults: readonly CostCenterDefault[] | null | undefined,
  type: CostSourceType,
): CostSourceRow[] {
  const booked = new Map(
    (defaults ?? []).filter((d) => d.source_type === type).map((d) => [d.source_id, d]),
  );
  return items
    .filter((item) => typeof item['id'] === 'string')
    .map((item) => {
      const id = String(item['id']);
      return {
        id,
        name:
          text(item['name']) || text(item['register_number']) || text(item['code']) || 'Unnamed',
        note: text(item['location']) || text(item['code']),
        costCenterId: booked.get(id)?.cost_center_id ?? '',
      };
    });
}
