import type { ErpRecord } from '@erp/kit/entity';
import { catalogPacks, type CatalogPack } from '@erp/kit/itemUnits';
import { str } from '@erp/kit/supplyStock';

/** A pack of a product as it is being typed. */
export interface PackDraft {
  readonly key: string;
  readonly name: string;
  readonly units: string;
  readonly price: string;
  readonly barcode: string;
  /** What else the saved row holds (its size and weight), kept when it is saved again. */
  readonly saved?: Readonly<Record<string, unknown>> | undefined;
}

export const newPack = (): PackDraft => ({
  key: crypto.randomUUID(),
  name: '',
  units: '',
  price: '',
  barcode: '',
});

const isObject = (raw: unknown): raw is Record<string, unknown> =>
  Boolean(raw) && typeof raw === 'object' && !Array.isArray(raw);

const packagingOf = (row: ErpRecord) => (isObject(row['packaging']) ? row['packaging'] : {});

/** Where the editable packs of a row are kept: a variant has a column of its own for them. */
const storedRows = (row: ErpRecord, variant: boolean): readonly Record<string, unknown>[] => {
  const packaging = packagingOf(row)['additional_packages'];
  const own = variant ? row['additional_packages'] : null;
  const list = Array.isArray(own) && own.length > 0 ? own : packaging;
  return Array.isArray(list) ? list.filter(isObject) : [];
};

const typed = (raw: unknown) => (raw === null || raw === undefined ? '' : String(raw));

export function packDrafts(row: ErpRecord, variant: boolean): PackDraft[] {
  return storedRows(row, variant).map((saved, index) => ({
    key: `saved-${index}`,
    name: str(saved['package_name'] ?? saved['name']),
    units: typed(saved['units_per_package']),
    price:
      Number(saved['package_price'] ?? saved['price']) > 0
        ? typed(saved['package_price'] ?? saved['price'])
        : '',
    barcode: str(saved['package_barcode'] ?? saved['barcode']),
    saved,
  }));
}

/** Packs the row has outside the editable list (its own packaging, set by an import or the API). */
export function fixedPacks(row: ErpRecord, variant: boolean): readonly CatalogPack[] {
  const editable = new Set(packDrafts(row, variant).map((pack) => pack.name.toLowerCase()));
  return catalogPacks(row).filter((pack) => !editable.has(pack.name.toLowerCase()));
}

/** What saving the packs sends, or what is wrong with them. */
export function packChange(
  row: ErpRecord,
  variant: boolean,
  drafts: readonly PackDraft[],
): { readonly values: Record<string, unknown> } | { readonly error: string } {
  const names = new Set(fixedPacks(row, variant).map((pack) => pack.name.toLowerCase()));
  const rows: Record<string, unknown>[] = [];
  for (const draft of drafts) {
    const name = draft.name.trim();
    const units = Number(draft.units);
    if (!name) return { error: 'Give every pack a name, like Case or Pallet.' };
    if (!draft.units.trim() || !Number.isFinite(units) || units <= 0)
      return { error: `Say how many one ${name} holds.` };
    const price = draft.price.trim() ? Number(draft.price) : null;
    if (price !== null && (!Number.isFinite(price) || price < 0))
      return { error: `The price of one ${name} must be zero or more.` };
    if (names.has(name.toLowerCase()))
      return { error: `${name} is listed twice. Give each pack its own name.` };
    names.add(name.toLowerCase());
    const kept = { ...draft.saved };
    for (const key of ['name', 'price', 'barcode']) delete kept[key];
    rows.push({
      ...kept,
      package_name: name,
      units_per_package: units,
      package_price: price,
      package_barcode: draft.barcode.trim() || null,
    });
  }
  return {
    values: variant
      ? { additional_packages: rows }
      : { packaging: { ...packagingOf(row), additional_packages: rows } },
  };
}

export const packsChanged = (
  row: ErpRecord,
  variant: boolean,
  drafts: readonly PackDraft[],
): boolean => {
  const figures = (packs: readonly PackDraft[]) =>
    JSON.stringify(packs.map(({ name, units, price, barcode }) => [name, units, price, barcode]));
  return figures(packDrafts(row, variant)) !== figures(drafts);
};
