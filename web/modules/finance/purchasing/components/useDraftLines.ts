import { useEffect, useRef, useState } from 'react';
import { collectPages } from '@erp/kit/collectPages';
import { listEntities } from '@erp-platform/api/client';
import { useErpResource } from '@erp-platform/api/useErpResource';

const newLine = () => ({
  key: crypto.randomUUID(),
  product: '',
  variant: '',
  quantity: '1',
  price: '',
});
type DraftLine = ReturnType<typeof newLine>;

export function useDraftLines(kind: 'purchase' | 'rfq') {
  const [lines, setLines] = useState(() => [newLine()]);
  const [removed, setRemoved] = useState<{ line: DraftLine; index: number } | null>(null);
  const autoPicked = useRef(new Set<string>());
  const productIds = [...new Set(lines.map((line) => line.product).filter(Boolean))].sort();
  const variants = useErpResource(
    productIds.length ? `entity:ProductVariant:${kind}:${JSON.stringify(productIds)}` : null,
    (signal) =>
      collectPages(
        (page, size) =>
          listEntities('ProductVariant', {
            page,
            size,
            sort: 'name',
            fields: ['id', 'product_id', 'name', 'sku', 'is_active', 'archived'],
            filter: { product_id: { $in: productIds } },
            signal,
          }),
        { maxPages: Infinity },
      ),
  );
  const byProduct = (id: string) =>
    variants.data?.items.filter((v) => v['product_id'] === id) ?? [];

  useEffect(() => {
    const items = variants.data?.items;
    if (!items) return;
    const patches = new Map<string, string>();
    for (const line of lines) {
      if (!line.product || line.variant) continue;
      const token = `${line.key}:${line.product}`;
      if (autoPicked.current.has(token)) continue;
      const active = items.filter(
        (v) => v['product_id'] === line.product && v['is_active'] !== false && !v['archived'],
      );
      if (active.length === 1 && typeof active[0]?.id === 'string') {
        autoPicked.current.add(token);
        patches.set(line.key, active[0].id);
      }
    }
    if (patches.size > 0) {
      setLines((current) =>
        current.map((item) => {
          const picked = patches.get(item.key);
          return picked && !item.variant ? { ...item, variant: picked } : item;
        }),
      );
    }
  }, [lines, variants.data]);

  const complete = (line: DraftLine) => {
    if (
      !line.product ||
      !variants.data ||
      variants.error ||
      !(Number(line.quantity) >= 0.0001) ||
      !Number.isFinite(Number(line.quantity))
    )
      return false;
    if (
      kind === 'purchase' &&
      (!line.price.trim() || !Number.isFinite(Number(line.price)) || Number(line.price) < 0)
    )
      return false;
    const options = byProduct(line.product);
    return options.length === 0
      ? !line.variant
      : options.some(
          (option) =>
            option.id === line.variant && option['is_active'] !== false && !option['archived'],
        );
  };
  const ready = lines.filter(complete).length;
  const update = (key: string, patch: Partial<DraftLine>) =>
    setLines((current) => current.map((item) => (item.key === key ? { ...item, ...patch } : item)));
  const add = () => {
    const line = newLine();
    setLines((current) => [...current, line]);
    return line.key;
  };
  const remove = (index: number) => {
    const line = lines[index];
    if (!line || lines.length < 2) return;
    setRemoved({ line, index });
    setLines((current) => current.filter((item) => item.key !== line.key));
  };
  const restore = () => {
    if (!removed) return;
    setLines((current) => [
      ...current.slice(0, removed.index),
      removed.line,
      ...current.slice(removed.index),
    ]);
    setRemoved(null);
  };
  const resetPrices = () => {
    setRemoved(null);
    setLines((current) => current.map((line) => ({ ...line, price: '' })));
  };
  return {
    lines,
    kind,
    ready,
    variants,
    byProduct,
    productIds,
    update,
    add,
    remove,
    removed,
    restore,
    resetPrices,
  };
}

export type DraftLinesState = ReturnType<typeof useDraftLines>;
